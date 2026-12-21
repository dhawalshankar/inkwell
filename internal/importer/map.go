package importer

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // the image has no zoneinfo
)

type MapOptions struct {
	// Seasons up to this number ran under the original's old rules: one direct
	// move per division boundary and playoffs in Division 1 only.
	OldRulesThrough int
}

var originalZone = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return loc
}()

const demoDivision = "Freundschaft"

// foldName compares names regardless of case, accents and punctuation.
func foldName(s string) string { return strings.ReplaceAll(TeamSlug(s), "-", "") }

type lineupEntry struct {
	player string
	name   string
}

type rosterKey struct {
	season int64
	player string
}

type seasonTeamKey struct {
	season int64
	team   string
}

type playerFacts struct {
	name     string
	nickname *string
	image    *string
}

type mapper struct {
	snap    *Snapshot
	aliases map[string]string
	opt     MapOptions
	plan    *Plan

	warnings    map[string]bool
	usedAliases map[string]string

	teams        map[string]*TeamRow
	teamBySource map[string]*TeamRow
	teamOrder    map[string]int
	demoTeams    map[string]bool
	slugByName   map[string]string
	logoByName   map[string]string
	seasonTeams  map[seasonTeamKey]*SeasonTeamRow

	relegations    []relegationMatch
	matchdays      map[string]*MatchdayRow
	matchIndex     map[int]int
	skippedMatches map[int]bool
	lineups        map[int][2][]lineupEntry

	players     map[string]*playerFacts
	rosters     map[rosterKey]*RosterRow
	rosterNames map[seasonTeamKey][]lineupEntry
}

// Map derives the rows of an import from snap. aliases maps a player's old
// slug to the canonical one; it applies to every slug of the source.
func Map(snap *Snapshot, aliases map[string]string, opt MapOptions) (*Plan, error) {
	m := &mapper{
		snap: snap, aliases: aliases, opt: opt,
		plan:        &Plan{Aliases: map[string]string{}, TeamSlugByName: map[string]string{}},
		warnings:    map[string]bool{},
		usedAliases: map[string]string{},
		teams:       map[string]*TeamRow{}, teamBySource: map[string]*TeamRow{}, teamOrder: map[string]int{}, demoTeams: map[string]bool{},
		slugByName: map[string]string{}, logoByName: map[string]string{},
		seasonTeams: map[seasonTeamKey]*SeasonTeamRow{},
		matchdays:   map[string]*MatchdayRow{}, matchIndex: map[int]int{}, skippedMatches: map[int]bool{},
		lineups: map[int][2][]lineupEntry{},
		players: map[string]*playerFacts{}, rosters: map[rosterKey]*RosterRow{},
		rosterNames: map[seasonTeamKey][]lineupEntry{},
	}
	if err := m.mapTeams(); err != nil {
		return nil, err
	}
	m.mapTeamLinks()
	var unjoined []int
	m.relegations, unjoined = joinRelegations(snap)
	for _, id := range unjoined {
		m.skippedMatches[id] = true
		m.warn("match:%d is in no match list and matches no relegation, skipped", id)
	}
	m.mapMatchdays()
	m.mapSeasons()
	m.mapStandings()
	for _, step := range []func() error{m.mapMatches, m.mapRelegations, m.mapRosters, m.mapDecks} {
		if err := step(); err != nil {
			return nil, err
		}
	}
	m.mapPlayers()
	m.mapStreams(m.mapStreamers())
	m.mapTournament()
	if err := m.finish(); err != nil {
		return nil, err
	}
	return m.plan, nil
}

func (m *mapper) warn(format string, args ...any) { m.warnings[fmt.Sprintf(format, args...)] = true }

func dateOnly(s string) string {
	if len(s) >= len(time.DateOnly) {
		return s[:len(time.DateOnly)]
	}
	return s
}

// parseOriginalTime reads a time the original gives without an offset as
// Europe/Berlin local time.
func parseOriginalTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(layout, s, originalZone); err == nil {
			return t, nil
		}
	}
	return time.Parse(time.RFC3339, s)
}

func utcString(t time.Time) *string {
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func (m *mapper) finish() error {
	p := m.plan
	slugs := map[string]string{}
	for _, t := range m.teams {
		if prev, ok := slugs[t.Slug]; ok {
			return fmt.Errorf("%s and %s share the slug %s", prev, t.SourceID, t.Slug)
		}
		slugs[t.Slug] = t.SourceID
		p.Teams = append(p.Teams, *t)
		p.TeamSlugByName[t.Name] = t.Slug
		if logo := m.logoByName[t.Name]; logo != "" {
			p.Files = append(p.Files, FileRow{Kind: FileLogo, OwnerSourceID: t.SourceID, URL: "/team-logo/" + logo})
		}
	}
	slices.SortFunc(p.Teams, func(a, b TeamRow) int {
		ia, okA := m.teamOrder[a.SourceID]
		ib, okB := m.teamOrder[b.SourceID]
		if okA != okB {
			if okA {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(ia, ib), cmp.Compare(a.Name, b.Name))
	})
	for _, st := range m.seasonTeams {
		p.SeasonTeams = append(p.SeasonTeams, *st)
	}
	slices.SortFunc(p.SeasonTeams, func(a, b SeasonTeamRow) int {
		return cmp.Or(cmp.Compare(a.SeasonID, b.SeasonID), cmp.Compare(a.TeamSourceID, b.TeamSourceID))
	})
	for _, r := range m.rosters {
		p.Rosters = append(p.Rosters, *r)
	}
	slices.SortFunc(p.Rosters, func(a, b RosterRow) int {
		return cmp.Or(cmp.Compare(a.SeasonID, b.SeasonID), cmp.Compare(a.PlayerSourceID, b.PlayerSourceID))
	})
	for _, md := range m.matchdays {
		p.Matchdays = append(p.Matchdays, *md)
	}
	slices.SortFunc(p.Matchdays, func(a, b MatchdayRow) int {
		return cmp.Or(cmp.Compare(a.SeasonID, b.SeasonID), cmp.Compare(a.No, b.No))
	})
	slices.SortFunc(p.Matches, func(a, b MatchRow) int {
		relA, relB := a.ID == 0, b.ID == 0
		if relA != relB {
			if relB {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.ID, b.ID), cmp.Compare(a.SeasonID, b.SeasonID), compareNumbered(a.SourceID, b.SourceID))
	})
	slices.SortFunc(p.Decks, func(a, b DeckRow) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(p.Streamers, func(a, b StreamerRow) int { return naturalCompare(a.SourceID, b.SourceID) })
	slices.SortFunc(p.Streams, func(a, b StreamRow) int { return naturalCompare(a.SourceID, b.SourceID) })
	slices.SortFunc(p.Files, func(a, b FileRow) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.OwnerSourceID, b.OwnerSourceID))
	})
	maps.Copy(p.Aliases, m.usedAliases)
	p.Warnings = slices.Sorted(maps.Keys(m.warnings))
	return nil
}

// compareNumbered orders "relegation:1:2" before "relegation:1:10".
func compareNumbered(a, b string) int {
	pa, na := cutLast(a)
	pb, nb := cutLast(b)
	ia, errA := strconv.Atoi(na)
	ib, errB := strconv.Atoi(nb)
	if pa != pb || errA != nil || errB != nil {
		return cmp.Compare(a, b)
	}
	return cmp.Compare(ia, ib)
}

func sortedByKey[V any](m map[int]V) []V {
	out := make([]V, 0, len(m))
	for _, k := range slices.Sorted(maps.Keys(m)) {
		out = append(out, m[k])
	}
	return out
}

func cutLast(s string) (string, string) {
	i := strings.LastIndexByte(s, ':')
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i+1:]
}
