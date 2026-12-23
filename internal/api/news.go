package api

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"inkwell/internal/store"
)

// The original's fields first, then ours.
type newsMatch struct {
	TeamA     string  `json:"teamA"`
	TeamB     string  `json:"teamB"`
	WinsA     int     `json:"winsA"`
	WinsB     int     `json:"winsB"`
	Division  string  `json:"division"`
	MatchDate *string `json:"matchDate"`

	ID         int64   `json:"id"`
	SlugA      string  `json:"slugA"`
	SlugB      string  `json:"slugB"`
	LogoA      *string `json:"logoA"`
	LogoB      *string `json:"logoB"`
	DivisionNo int     `json:"divisionNo"`
	Overtime   int     `json:"overtime"`
	Awarded    bool    `json:"awarded"`
	// As in matchListItem.
	Winner    *string            `json:"winner"`
	DecidedBy store.DachDecision `json:"decidedBy,omitempty"`
	// A match of a dach2027 season, whose divisions are called Liga 1 and Liga 2.
	DACH bool `json:"dach2027"`
}

// newsRecap is one matchday's recap, built from its finished, published matches.
type newsRecap struct {
	Spieltag string      `json:"spieltag"`
	DateFrom *string     `json:"dateFrom"`
	DateTo   *string     `json:"dateTo"`
	Headline string      `json:"headline"`
	Intro    string      `json:"intro"`
	Matches  []newsMatch `json:"matches"`

	MatchdayID int64 `json:"matchdayId"`
	MatchdayNo int   `json:"matchdayNo"`
	SetNo      *int  `json:"setNo"`
	// The match the headline is about.
	HeadlineMatchID int64 `json:"headlineMatchId"`
	Draws           int   `json:"draws"`
	// All regular matches of the matchday, finished or not.
	Scheduled int `json:"scheduled"`
}

type newsPost struct {
	ID          int64  `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	Season      *int64 `json:"season"`
	PublishedAt string `json:"publishedAt"`
	Pinned      bool   `json:"pinned"`
}

type newsResponse struct {
	Season      *int64      `json:"season"`
	Items       []newsRecap `json:"items"`
	GeneratedAt int64       `json:"generatedAt"`

	CurrentSeason *int64         `json:"currentSeason"`
	SeasonOptions []store.Season `json:"seasonOptions"`
	Posts         []newsPost     `json:"posts"`
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// joinAnd is "1", "1 und 2", "1, 2 und 3".
func joinAnd(items []string) string {
	if len(items) <= 1 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " und " + items[len(items)-1]
}

// recapText is a matchday's headline and intro, about its clearest win (the
// first one, by date, if several are as clear). Our own wording, not the original's.
func recapText(no, scheduled int, matches []store.MatchSummary) (headline, intro string, about int64) {
	best := matches[0]
	margin := func(m store.MatchSummary) int {
		if m.DecidedBy == store.DachByNoShow {
			return 0 // nobody played it
		}
		return max(m.GamesA-m.GamesB, m.GamesB-m.GamesA)
	}
	divisions := []int{}
	draws := 0
	for _, m := range matches {
		if margin(m) > margin(best) {
			best = m
		}
		if !slices.Contains(divisions, m.Division) {
			divisions = append(divisions, m.Division)
		}
		if m.Drawn() {
			draws++
		}
	}
	slices.Sort(divisions)
	divs := make([]string, len(divisions))
	for i, d := range divisions {
		divs[i] = strconv.Itoa(d)
	}

	level := "Division"
	if matches[0].IsDuel {
		level = "Liga"
	}
	if len(matches) < scheduled {
		intro = fmt.Sprintf("Vom %d. Spieltag sind %d von %s gespielt, in %s %s.",
			no, len(matches), plural(scheduled, "Match", "Matches"), level, joinAnd(divs))
	} else if len(matches) == 1 {
		intro = fmt.Sprintf("Am %d. Spieltag wurde 1 Match in %s %s gespielt.", no, level, joinAnd(divs))
	} else {
		intro = fmt.Sprintf("Am %d. Spieltag wurden %d Matches in %s %s gespielt.", no, len(matches), level, joinAnd(divs))
	}
	winner, loser, w, l := best.TeamA.Name, best.TeamB.Name, best.GamesA, best.GamesB
	if best.Winner() == "b" {
		winner, loser, w, l = loser, winner, l, w
		best.DuelGamesA, best.DuelGamesB = best.DuelGamesB, best.DuelGamesA // the note follows the score
	}
	if best.Winner() == "" {
		headline = fmt.Sprintf("Spieltag %d: %s und %s trennen sich %d:%d", no, winner, loser, w, l)
	} else {
		headline = fmt.Sprintf("Spieltag %d: %s gewinnt %d:%d gegen %s", no, winner, w, l, loser)
		if note := best.DecisionNote(); note != "" {
			headline += " (" + note + ")"
		}
	}
	if margin(best) > 0 {
		intro += fmt.Sprintf(" Den deutlichsten Sieg holte %s mit %d:%d gegen %s.", winner, w, l, loser)
	}
	switch {
	case draws == len(matches) && draws > 1:
		intro += " Alle endeten unentschieden."
	case draws == 1 && len(matches) > 1:
		intro += " Ein Match endete unentschieden."
	case draws > 1:
		intro += fmt.Sprintf(" %d endeten unentschieden.", draws)
	}
	return headline, intro, best.ID
}

// newsRecaps builds a recap for every matchday of the season with at least one
// finished, published regular match, the latest matchday first. Knockout
// matches aren't in it, as on the original.
func newsRecaps(matchdays []store.Matchday, matches []store.MatchSummary) []newsRecap {
	byMatchday := map[int64][]store.MatchSummary{}
	scheduled := map[int64]int{}
	for _, m := range matches {
		if m.Stage != "regular" || m.MatchdayID == nil {
			continue
		}
		scheduled[*m.MatchdayID]++
		if m.Final() {
			byMatchday[*m.MatchdayID] = append(byMatchday[*m.MatchdayID], m)
		}
	}
	out := []newsRecap{}
	for i := len(matchdays) - 1; i >= 0; i-- {
		md := matchdays[i]
		ms := byMatchday[md.ID]
		if len(ms) == 0 {
			continue
		}
		r := newsRecap{Spieltag: strconv.Itoa(md.No), DateFrom: md.DateFrom, DateTo: md.DateTo,
			Matches: make([]newsMatch, 0, len(ms)), MatchdayID: md.ID, MatchdayNo: md.No, SetNo: md.SetNo,
			Scheduled: scheduled[md.ID]}
		r.Headline, r.Intro, r.HeadlineMatchID = recapText(md.No, r.Scheduled, ms)
		for _, m := range ms {
			if m.Drawn() {
				r.Draws++
			}
			r.Matches = append(r.Matches, newsMatch{
				TeamA: m.TeamA.Name, TeamB: m.TeamB.Name, WinsA: m.GamesA, WinsB: m.GamesB,
				Division: strconv.Itoa(m.Division), MatchDate: localMatchDate(m.ScheduledAt),
				ID: m.ID, SlugA: m.TeamA.Slug, SlugB: m.TeamB.Slug, LogoA: logoSlug(m.TeamA), LogoB: logoSlug(m.TeamB),
				DivisionNo: m.Division, Overtime: m.Overtime, Awarded: m.Awarded,
				Winner: matchWinner(m), DecidedBy: m.DecidedBy, DACH: m.IsDuel,
			})
		}
		out = append(out, r)
	}
	return out
}

// news is /api/public/news?season=: the original's matchday recaps of a season
// (the current one by default), plus our posts written by hand, of that season
// or of none. It isn't ETag-cached: a scheduled post goes live with time, not
// with a write.
func (a *API) news(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	sc, err := a.seasons(r)
	if err != nil {
		return err
	}
	now := time.Now()
	resp := newsResponse{Season: seasonID(sc.selected), Items: []newsRecap{}, GeneratedAt: now.UnixMilli(),
		CurrentSeason: seasonID(sc.current), SeasonOptions: sc.all, Posts: []newsPost{}}
	posts, err := a.store.NewsPosts(ctx, now)
	if err != nil {
		return err
	}
	for _, p := range posts {
		if p.SeasonID != nil && (sc.selected == nil || *p.SeasonID != sc.selected.ID) {
			continue
		}
		resp.Posts = append(resp.Posts, newsPost{ID: p.ID, Slug: p.Slug, Title: p.Title, Body: p.Body,
			Season: p.SeasonID, PublishedAt: p.PublishedAt.UTC().Format(time.RFC3339), Pinned: p.Pinned})
	}
	if sc.selected != nil {
		matchdays, err := a.store.Matchdays(ctx, &sc.selected.ID)
		if err != nil {
			return err
		}
		matches, err := a.store.Matches(ctx, &sc.selected.ID)
		if err != nil {
			return err
		}
		resp.Items = newsRecaps(matchdays, matches)
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, resp)
	return nil
}

// newsPostPage is /api/public/news/{slug}: one post, once it is published and
// its time is reached. Not ETag-cached, like the list.
func (a *API) newsPostPage(w http.ResponseWriter, r *http.Request) error {
	p, err := a.store.NewsPostBySlug(r.Context(), r.PathValue("slug"), time.Now())
	if err != nil {
		return err
	}
	if p == nil {
		return NotFound("Unbekannter Beitrag")
	}
	resp := newsPostResponse{newsPost: newsPost{ID: p.ID, Slug: p.Slug, Title: p.Title, Body: p.Body,
		Season: p.SeasonID, PublishedAt: p.PublishedAt.UTC().Format(time.RFC3339), Pinned: p.Pinned}}
	if p.SeasonID != nil {
		seasons, err := a.store.Seasons(r.Context())
		if err != nil {
			return err
		}
		for _, se := range seasons {
			if se.ID == *p.SeasonID {
				resp.SeasonName = &se.Name
			}
		}
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, resp)
	return nil
}

type newsPostResponse struct {
	newsPost
	SeasonName *string `json:"seasonName"`
}

// NewsTitle is a post's page title and description for the SPA's head, or ok
// false if there is no such published post.
func (a *API) NewsTitle(r *http.Request, slug string) (title, description string, ok bool, err error) {
	p, err := a.store.NewsPostBySlug(r.Context(), slug, time.Now())
	if err != nil || p == nil {
		return "", "", false, err
	}
	return p.Title, newsExcerpt(p.Body), true, nil
}

var markdownMarks = strings.NewReplacer("*", "", "_", "", "`", "")

// newsExcerpt is the first paragraph of a post's Markdown as plain text, cut to a description's length.
func newsExcerpt(body string) string {
	for _, para := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n\n") {
		if strings.HasPrefix(strings.TrimSpace(para), "#") {
			continue
		}
		text := oneLine(markdownMarks.Replace(strings.TrimLeft(para, ">-+ \t\n")))
		if text == "" {
			continue
		}
		if r := []rune(text); len(r) > 160 {
			text = strings.TrimSpace(string(r[:157])) + "…"
		}
		return text
	}
	return "Neuigkeiten aus der Lorcana-Teamliga."
}

type pageResponse struct {
	Slug      string  `json:"slug"`
	Title     string  `json:"title"`
	Body      string  `json:"body"`
	UpdatedAt *string `json:"updatedAt"`
}

// page is /api/public/page/{slug}: a static page's Markdown. Ours; the
// original's pages are part of its bundle.
func (a *API) page(w http.ResponseWriter, r *http.Request) error {
	p, err := a.store.Page(r.Context(), r.PathValue("slug"))
	if err != nil {
		return err
	}
	if p == nil {
		return NotFound("Unbekannte Seite")
	}
	writeJSON(w, pageResponse{Slug: p.Slug, Title: p.Title, Body: p.Body, UpdatedAt: p.UpdatedAt})
	return nil
}
