package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"inkwell/internal/api"
	"inkwell/internal/store"
)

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
       account disable|enable <email>
       account erase <email>            anonymise the account for good (DSGVO)`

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
	case args[0] == "erase" && len(args) == 2:
		acc, err := byEmail()
		if err != nil {
			return err
		}
		return st.EraseAccount(ctx, acc.ID, nil, time.Now())
	}
	return usage
}
