package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"inkwell/internal/api"
	"inkwell/internal/cards"
	"inkwell/internal/importer"
	"inkwell/internal/mail"
	"inkwell/internal/store"
)

type config struct {
	dataDir   string
	webDir    string
	port      string
	publicURL string
	// Where cards are synced from: the Lorcast API, or a directory like testdata/lorcast.
	lorcast  string
	cardSync bool
	// Where /admin/spieltage reads the original site's calendar: its URL, a
	// directory recorded with import --record, or "off".
	original string
	// How password reset mails go out; nil is mail.Off.
	mail mail.Sender
	// Invited as the first admin when the database has no accounts yet.
	bootstrapEmail string
	// Where commands print their results; nil is stdout.
	out io.Writer
}

func (c config) stdout() io.Writer {
	if c.out == nil {
		return os.Stdout
	}
	return c.out
}

func (c config) userAgent() string { return "Inkwell (+" + c.publicURL + ")" }

func (c config) importerUserAgent() string { return "Inkwell importer (+" + c.publicURL + ")" }

func (c config) images(st *store.Store) *cards.Images {
	return &cards.Images{Dir: filepath.Join(c.dataDir, "cache", "cards"), Store: st, UserAgent: c.userAgent()}
}

func main() {
	cfg := config{
		dataDir:   envOr("DATA_DIR", "data"),
		webDir:    envOr("WEB_DIR", "web/dist"),
		port:      envOr("PORT", "8080"),
		publicURL: strings.TrimRight(envOr("PUBLIC_URL", "https://inkwell.siebert.ai"), "/"),
		lorcast:   envOr("LORCAST_URL", "https://api.lorcast.com/v0"),
		original:  envOr("ORIGINAL_URL", originalSite),
		cardSync:  os.Getenv("CARD_SYNC") != "off",

		bootstrapEmail: os.Getenv("ADMIN_BOOTSTRAP_EMAIL"),
	}
	mailer, err := mail.FromEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	cfg.mail = mailer
	if err := os.MkdirAll(cfg.dataDir, 0o755); err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(filepath.Join(cfg.dataDir, "inkwell.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()

	if len(os.Args) > 1 {
		if err := runCommand(st, cfg, os.Args[1:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := seedOnStart(context.Background(), st, os.Getenv("SEED")); err != nil {
		log.Fatal(err)
	}
	if err := bootstrapAdmin(context.Background(), st, cfg); err != nil {
		log.Fatal(err)
	}
	switch cfg.mail.(type) {
	case mail.Off:
		log.Printf("mail is off (SMTP_HOST unset): password reset mails aren't sent")
	case mail.Log:
		log.Printf("MAIL_LOG=1: mails are written to this log, not sent")
	}

	images := cfg.images(st)
	httpSrv := &http.Server{
		Addr:              ":" + cfg.port,
		Handler:           routes(st, cfg, images),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if cfg.cardSync {
		go cards.Keep(ctx, st, cards.NewSource(cfg.lorcast, cfg.userAgent()), images)
	}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()

	log.Printf("listening on %s", httpSrv.Addr)
	if err := httpSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-drained
}

func runCommand(st *store.Store, cfg config, args []string) error {
	switch args[0] {
	case "seed":
		dir := demoDir
		if len(args) > 1 {
			dir = args[1]
		}
		return seed(context.Background(), st, dir)
	case "cards-sync":
		// From $LORCAST_URL, or the URL or directory given.
		from := cfg.lorcast
		if len(args) > 1 {
			from = args[1]
		}
		res, err := cards.Sync(context.Background(), st, cards.NewSource(from, cfg.userAgent()))
		if err != nil {
			return fmt.Errorf("cards-sync %s: %w", from, err)
		}
		cfg.images(st).Forget(res.ChangedImages)
		log.Printf("synced %d cards in %d sets from %s", res.Cards, res.Sets, from)
		return nil
	case "import":
		return importCommand(st, cfg, args[1:])
	case "alias":
		return aliasCommand(st, cfg, args[1:])
	case "account":
		return accountCommand(st, cfg, args[1:])
	default:
		return fmt.Errorf("unknown command %q (known: seed, cards-sync, import, alias, account)", args[0])
	}
}

const originalSite = "https://luminariteamliga.de"

func importCommand(st *store.Store, cfg config, args []string) error {
	fl := flag.NewFlagSet("import", flag.ContinueOnError)
	from := fl.String("from", originalSite, "the original site's base URL")
	archive := fl.String("from-archive", "", "read a site recorded with --record from this directory instead")
	dryRun := fl.Bool("dry-run", false, "only import into a temporary copy of the database and print the diff and report")
	force := fl.Bool("force", false, "write to the database even if verification fails")
	record := fl.String("record", "", "save every response in this directory, for --from-archive")
	noFiles := fl.Bool("no-files", false, "skip team logos and player photos")
	oldRules := fl.Int("old-rules-through", 2, "the last season played with one playoff division and one direct move")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() > 0 {
		return fmt.Errorf("import: unexpected arguments %q", fl.Args())
	}
	fromSet := false
	fl.Visit(func(f *flag.Flag) { fromSet = fromSet || f.Name == "from" })
	if fromSet && *archive != "" {
		return errors.New("import: --from and --from-archive exclude each other")
	}
	src := importer.NewHTTP(*from, cfg.importerUserAgent())
	if *archive != "" {
		src = importer.NewDir(*archive)
	}
	if *record != "" {
		src = importer.Record(src, *record)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	res, err := importer.Run(ctx, st, importer.Options{
		Source: src, DataDir: cfg.dataDir, DryRun: *dryRun, NoFiles: *noFiles, Force: *force,
		MapOptions: importer.MapOptions{OldRulesThrough: *oldRules}, Log: log.Printf,
	})
	if err != nil {
		return fmt.Errorf("import: %w", err)
	}
	out := cfg.stdout()
	fmt.Fprint(out, res.Diff)
	fmt.Fprint(out, res.Report)
	switch {
	case *dryRun:
		fmt.Fprintln(out, "dry run: nothing was written")
	case !res.Applied:
		fmt.Fprintln(out, "verification failed: nothing was written (--force writes anyway)")
	case res.Report.Failed():
		fmt.Fprintln(out, "verification failed, written anyway (--force)")
	default:
		fmt.Fprintln(out, "written")
	}
	if res.Report.Failed() {
		return fmt.Errorf("import: verification found %d differences", len(res.Report.Failures))
	}
	return nil
}

func aliasCommand(st *store.Store, cfg config, args []string) error {
	ctx := context.Background()
	usage := errors.New("usage: alias add <alias> <canonical> [note…] | alias rm <alias> | alias list")
	if len(args) == 0 {
		return usage
	}
	switch {
	case args[0] == "add" && len(args) >= 3:
		return st.AddAlias(ctx, args[1], args[2], strings.Join(args[3:], " "))
	case args[0] == "rm" && len(args) == 2:
		return st.RemoveAlias(ctx, args[1])
	case args[0] == "list" && len(args) == 1:
		list, err := st.AliasList(ctx)
		if err != nil {
			return err
		}
		for _, a := range list {
			line := a.Alias + " → " + a.Slug
			if a.Note != nil {
				line += "  # " + *a.Note
			}
			fmt.Fprintln(cfg.stdout(), line)
		}
		return nil
	}
	return usage
}

// bootstrapAdmin invites $ADMIN_BOOTSTRAP_EMAIL as admin into a database
// without accounts and prints the link, once: after that the account exists.
// If the link expires unused, `account invite` makes a new one.
func bootstrapAdmin(ctx context.Context, st *store.Store, cfg config) error {
	if cfg.bootstrapEmail == "" {
		return nil
	}
	has, err := st.HasAccounts(ctx)
	if err != nil || has {
		return err
	}
	token, err := st.Invite(ctx, cfg.bootstrapEmail, []string{"admin"}, nil, time.Now())
	if err != nil {
		return fmt.Errorf("ADMIN_BOOTSTRAP_EMAIL: %w", err)
	}
	log.Printf("ADMIN_BOOTSTRAP_EMAIL: invited %s as admin; the link is valid for %v and shown only now:\n%s",
		store.NormalizeEmail(cfg.bootstrapEmail), store.InviteTTL, api.New(st, cfg.publicURL).InviteURL(token))
	return nil
}

const accountUsage = `usage: account list
       account invite <email> [role…]   (roles: admin, manager, judge, streamer)
       account reset <email>            print a password reset link
       account roles <email> [role…]    replace the roles
       account disable|enable <email>`

// accountCommand manages accounts from the command line, for when no admin can
// log in (/admin/konten does the same); links are printed, not mailed.
func accountCommand(st *store.Store, cfg config, args []string) error {
	ctx := context.Background()
	usage := errors.New(accountUsage)
	if len(args) == 0 {
		return usage
	}
	links := api.New(st, cfg.publicURL)
	out := cfg.stdout()
	byEmail := func() (*store.Account, error) {
		acc, err := st.AccountByEmail(ctx, args[1])
		if errors.Is(err, store.ErrNoAccount) {
			return nil, fmt.Errorf("no account with email %q", store.NormalizeEmail(args[1]))
		}
		return acc, err
	}
	switch {
	case args[0] == "list" && len(args) == 1:
		list, err := st.Accounts(ctx)
		if err != nil {
			return err
		}
		for _, a := range list {
			state := "active"
			if a.Disabled {
				state = "disabled"
			} else if a.PasswordHash == "" {
				state = "invited"
			}
			fmt.Fprintf(out, "%s\t%s\t%s\t%s\n", a.Email, a.Name, strings.Join(a.Roles, ","), state)
		}
		return nil
	case args[0] == "invite" && len(args) >= 2:
		token, err := st.Invite(ctx, args[1], args[2:], nil, time.Now())
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "invite link for %s, valid for %v:\n%s\n", store.NormalizeEmail(args[1]), store.InviteTTL, links.InviteURL(token))
		return nil
	case args[0] == "reset" && len(args) == 2:
		acc, err := byEmail()
		if err != nil {
			return err
		}
		token, err := st.ResetLink(ctx, acc.ID, nil, time.Now())
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "password reset link for %s, valid for %v:\n%s\n", acc.Email, store.ResetTTL, links.ResetURL(token))
		return nil
	case args[0] == "roles" && len(args) >= 2:
		acc, err := byEmail()
		if err != nil {
			return err
		}
		return st.SetRoles(ctx, acc.ID, args[2:], nil)
	case (args[0] == "disable" || args[0] == "enable") && len(args) == 2:
		acc, err := byEmail()
		if err != nil {
			return err
		}
		return st.SetDisabled(ctx, acc.ID, args[0] == "disable", nil, time.Now())
	}
	return usage
}

// The fixture league as numbered files, for `seed` and SEED=demo.
const demoDir = "testdata/demo"

func seed(ctx context.Context, st *store.Store, dir string) error {
	loaded, err := st.SeedDemo(ctx, os.DirFS(dir))
	if err != nil {
		return fmt.Errorf("seed %s: %w", dir, err)
	}
	if len(loaded) == 0 {
		log.Printf("seed %s: demo data is up to date", dir)
	} else {
		log.Printf("seed %s: loaded %s", dir, strings.Join(loaded, ", "))
	}
	return nil
}

// seedOnStart runs the demo seed when SEED is set, which only the staging stack
// does (.doco-cd.yml). "demo" fills an empty database with the fixture league
// and later adds new demo files to it; a database the demo seed didn't fill
// (real data, e.g. a copy of production) is left alone. Nothing is deleted.
func seedOnStart(ctx context.Context, st *store.Store, mode string) error {
	switch mode {
	case "":
		return nil
	case "demo":
		err := seed(ctx, st, demoDir)
		if errors.Is(err, store.ErrNotEmpty) {
			log.Printf("SEED=demo: database has data the demo seed didn't load, not seeding")
			return nil
		}
		return err
	default:
		return fmt.Errorf("unknown SEED %q (known: demo)", mode)
	}
}

// originalSource is the original site for the calendar import, nil when off.
func (c config) originalSource() importer.Source {
	switch {
	case c.original == "" || c.original == "off":
		return nil
	case strings.HasPrefix(c.original, "http://") || strings.HasPrefix(c.original, "https://"):
		return importer.NewHTTP(c.original, c.importerUserAgent())
	}
	return importer.NewDir(c.original)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func routes(st *store.Store, cfg config, images *cards.Images) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	a := api.New(st, cfg.publicURL).WithDataDir(cfg.dataDir)
	if cfg.mail != nil {
		a.WithMail(cfg.mail)
	}
	if src := cfg.originalSource(); src != nil {
		a.WithOriginalCalendar(func(ctx context.Context, season int) (*api.OriginalCalendar, error) {
			c, err := importer.FetchCalendar(ctx, src, season)
			if err != nil {
				return nil, err
			}
			return &api.OriginalCalendar{Season: c.Season, Seasons: c.Seasons, Matchdays: c.Matchdays}, nil
		})
	}
	mux.Handle("/api/", a)
	mux.Handle("GET /calendar.ics", a)
	mux.Handle("GET /media/cards/{id}", images)
	mux.Handle("GET /media/teams/{slug}", a)
	mux.Handle("GET /media/players/{slug}", a)
	mux.Handle("/", &spa{dir: cfg.webDir, publicURL: cfg.publicURL, lookup: a})
	return secureHeaders(mux)
}

// Only 'self': third-party content (card images, map tiles) must be proxied
// through our origin rather than allowed here. The style nonce is for the
// <style> elements Radix injects at runtime (scroll lock); see spa.go.
func contentSecurityPolicy(styleNonce string) string {
	style := "style-src 'self'"
	if styleNonce != "" {
		style += " 'nonce-" + styleNonce + "'"
	}
	return "default-src 'self'; script-src 'self'; " + style + "; " +
		"img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; object-src 'none'; " +
		"base-uri 'self'; form-action 'self'; frame-ancestors 'self'"
}

func secureHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hdr := w.Header()
		hdr.Set("Content-Security-Policy", contentSecurityPolicy(""))
		hdr.Set("X-Content-Type-Options", "nosniff")
		hdr.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		hdr.Set("X-Frame-Options", "SAMEORIGIN")
		h.ServeHTTP(w, r)
	})
}
