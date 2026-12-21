package importer

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
)

// Snapshot is everything the import reads from the original, as it sent it.
type Snapshot struct {
	CurrentSeason int
	// Ascending.
	Seasons []int
	// Season → division (1, 2) → table.
	Standings  map[int]map[int]*Standings
	Elo        map[int]*EloRanking
	Postseason map[int]*Postseason
	Stats      map[int]*Stats
	Teams      []Team
	// Every season's matches, without relegation matches.
	Matches []MatchListing
	// The listed matches' details, plus those of matches only a deck refers to:
	// relegation matches, which Postseason lists under ids of their own.
	MatchDetails map[int]*MatchDetail
	Calendar     []CalendarEvent
	Decks        []DeckListing
	DeckDetails  map[int]*Deck
	PlayerIndex  []PlayerSummary
	// By slug as the original spells it, before aliases.
	PlayerPages map[string]*PlayerPage
	// The current season's teams, by slug.
	TeamPages map[string]*TeamPage
	Streamers []Streamer
	Streams   []Stream
	// Nil if the original has none.
	Tournament *TournamentCurrent
	// Paths that answered 404 and were skipped.
	NotFound []string
}

const progressEvery = 25

type fetcher struct {
	ctx  context.Context
	src  Source
	log  func(format string, args ...any)
	snap *Snapshot
}

// Fetch reads the whole site: per season its tables, ELO list, postseason and
// sets; then teams, matches, the calendar, decks, players, streamers,
// streams and the qualifier. A missing match, deck, player or team page,
// streamer or stream list or qualifier is skipped and listed in NotFound;
// anything else missing fails the fetch.
func Fetch(ctx context.Context, src Source, log func(format string, args ...any)) (*Snapshot, error) {
	if log == nil {
		log = func(string, ...any) {}
	}
	f := &fetcher{ctx: ctx, src: src, log: log, snap: &Snapshot{
		Standings: map[int]map[int]*Standings{}, Elo: map[int]*EloRanking{},
		Postseason: map[int]*Postseason{}, Stats: map[int]*Stats{},
		MatchDetails: map[int]*MatchDetail{}, DeckDetails: map[int]*Deck{},
		PlayerPages: map[string]*PlayerPage{}, TeamPages: map[string]*TeamPage{},
	}}
	for _, step := range []func() error{f.seasons, f.teams, f.matches, f.calendar, f.decks, f.players, f.teamPages, f.streams, f.tournament} {
		if err := step(); err != nil {
			return nil, err
		}
	}
	slices.Sort(f.snap.NotFound)
	return f.snap, nil
}

func (f *fetcher) get(path string, v any) error { return f.src.JSON(f.ctx, path, v) }

func (f *fetcher) optional(path string, v any) (bool, error) {
	err := f.get(path, v)
	if errors.Is(err, ErrNotFound) {
		f.snap.NotFound = append(f.snap.NotFound, path)
		f.log("%s: not found, skipped", path)
		return false, nil
	}
	return err == nil, err
}

func (f *fetcher) progress(what string, done, total int) {
	if done%progressEvery == 0 || done == total {
		f.log("%s %d/%d", what, done, total)
	}
}

func (f *fetcher) seasons() error {
	var first Standings
	if err := f.get("/api/table/1", &first); err != nil {
		return err
	}
	if len(first.Seasons) == 0 {
		return errors.New("/api/table/1 lists no seasons")
	}
	s := f.snap
	s.CurrentSeason = first.CurrentSeason
	s.Seasons = slices.Sorted(slices.Values(first.Seasons))
	s.Seasons = slices.Compact(s.Seasons)
	f.log("seasons %v, current %d", s.Seasons, s.CurrentSeason)
	for _, season := range s.Seasons {
		s.Standings[season] = map[int]*Standings{}
		for div := 1; div <= 2; div++ {
			var st Standings
			if err := f.get(fmt.Sprintf("/api/table/%d?season=%d", div, season), &st); err != nil {
				return err
			}
			s.Standings[season][div] = &st
		}
		var elo EloRanking
		var post Postseason
		var stats Stats
		for _, r := range []struct {
			endpoint string
			v        any
		}{{"elo", &elo}, {"postseason", &post}, {"stats", &stats}} {
			if err := f.get(fmt.Sprintf("/api/public/%s?season=%d", r.endpoint, season), r.v); err != nil {
				return err
			}
		}
		s.Elo[season], s.Postseason[season], s.Stats[season] = &elo, &post, &stats
	}
	return nil
}

func (f *fetcher) teams() error {
	if err := f.get("/api/teams", &f.snap.Teams); err != nil {
		return err
	}
	f.log("teams %d", len(f.snap.Teams))
	return nil
}

func (f *fetcher) matches() error {
	var list MatchList
	if err := f.get("/api/public/matches", &list); err != nil {
		return err
	}
	f.snap.Matches = list.Matches
	for i, m := range list.Matches {
		var d MatchDetail
		ok, err := f.optional(fmt.Sprintf("/api/public/match/%d", m.ID), &d)
		if err != nil {
			return err
		}
		if ok {
			f.snap.MatchDetails[m.ID] = &d
		}
		f.progress("matches", i+1, len(list.Matches))
	}
	return nil
}

func (f *fetcher) calendar() error {
	var c Calendar
	if err := f.get("/api/public/calendar-events", &c); err != nil {
		return err
	}
	f.snap.Calendar = c.Events
	return nil
}

func (f *fetcher) decks() error {
	var list DeckList
	if err := f.get("/api/public/decks", &list); err != nil {
		return err
	}
	f.snap.Decks = list.Decks
	for i, d := range list.Decks {
		var deck Deck
		ok, err := f.optional(fmt.Sprintf("/api/public/deck/%d", d.ID), &deck)
		if err != nil {
			return err
		}
		if ok {
			f.snap.DeckDetails[d.ID] = &deck
		}
		f.progress("decks", i+1, len(list.Decks))
	}
	unlisted := map[int]bool{}
	for _, d := range list.Decks {
		unlisted[d.MatchID] = true
	}
	for _, m := range f.snap.Matches {
		delete(unlisted, m.ID)
	}
	for _, id := range slices.Sorted(maps.Keys(unlisted)) {
		var d MatchDetail
		ok, err := f.optional(fmt.Sprintf("/api/public/match/%d", id), &d)
		if err != nil {
			return err
		}
		if ok {
			f.snap.MatchDetails[id] = &d
		}
	}
	return nil
}

// players reads a page for every slug the site mentions: in an ELO list, a
// lineup or the players index.
func (f *fetcher) players() error {
	var index PlayerIndex
	if err := f.get("/api/players/index", &index); err != nil {
		return err
	}
	f.snap.PlayerIndex = index.Players

	seen := map[string]bool{}
	for _, elo := range f.snap.Elo {
		for _, div := range elo.Divisions {
			for _, p := range div.Players {
				seen[p.Slug] = true
			}
		}
	}
	for _, d := range f.snap.MatchDetails {
		for _, t := range d.Tables {
			for _, side := range []TableSide{t.A, t.B} {
				if side.PlayerSlug != nil {
					seen[*side.PlayerSlug] = true
				}
			}
		}
	}
	for _, p := range index.Players {
		seen[p.Slug] = true
	}
	delete(seen, "")

	slugs := slices.Sorted(maps.Keys(seen))
	for i, slug := range slugs {
		var page PlayerPage
		ok, err := f.optional("/api/player/"+url.PathEscape(slug), &page)
		if err != nil {
			return err
		}
		if ok {
			f.snap.PlayerPages[slug] = &page
		}
		f.progress("players", i+1, len(slugs))
	}
	return nil
}

// teamPages reads the pages of the current season's teams, whose slug a match
// detail gives (or, for a team without one, the slug the original derives).
func (f *fetcher) teamPages() error {
	slugByName := map[string]string{}
	for _, d := range f.snap.MatchDetails {
		for _, t := range []TeamRef{d.TeamA, d.TeamB} {
			if t.Slug != "" {
				slugByName[t.Name] = t.Slug
			}
		}
	}
	var slugs []string
	for div := 1; div <= 2; div++ {
		st := f.snap.Standings[f.snap.CurrentSeason][div]
		if st == nil {
			continue
		}
		for _, row := range st.Rows {
			slug := slugByName[row.Team]
			if slug == "" {
				slug = TeamSlug(row.Team)
			}
			slugs = append(slugs, slug)
		}
	}
	slices.Sort(slugs)
	slugs = slices.Compact(slugs)
	for _, slug := range slugs {
		var page TeamPage
		ok, err := f.optional("/api/public/team/"+url.PathEscape(slug), &page)
		if err != nil {
			return err
		}
		if ok {
			f.snap.TeamPages[slug] = &page
		}
	}
	f.log("team pages %d", len(f.snap.TeamPages))
	return nil
}

const (
	streamersPath  = "/api/public/streamers"
	streamsPath    = "/api/public/streams"
	tournamentPath = "/api/public/tournament-current"
)

func (f *fetcher) streams() error {
	var streamers StreamerList
	if _, err := f.optional(streamersPath, &streamers); err != nil {
		return err
	}
	var streams StreamList
	if _, err := f.optional(streamsPath, &streams); err != nil {
		return err
	}
	f.snap.Streamers, f.snap.Streams = streamers.Streamers, streams.Streams
	f.log("streamers %d, streams %d", len(f.snap.Streamers), len(f.snap.Streams))
	return nil
}

func (f *fetcher) tournament() error {
	var t TournamentCurrent
	ok, err := f.optional(tournamentPath, &t)
	if ok && t.Tournament != nil {
		f.snap.Tournament = &t
	}
	return err
}
