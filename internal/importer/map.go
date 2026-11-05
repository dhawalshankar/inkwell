package importer

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // the image has no zoneinfo

	"inkwell/internal/league"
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

var stageByLabel = map[string]string{
	"Halbfinale 1": "semi1", "Halbfinale 2": "semi2", "Finale": "final", "Spiel um Platz 3": "third",
}

var knownInks = map[string]bool{"amber": true, "amethyst": true, "emerald": true, "ruby": true, "sapphire": true, "steel": true}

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
	if err := m.finish(); err != nil {
		return nil, err
	}
	return m.plan, nil
}

func (m *mapper) warn(format string, args ...any) { m.warnings[fmt.Sprintf(format, args...)] = true }

func (m *mapper) player(slug string) string {
	canonical := slug
	if c, ok := m.aliases[slug]; ok {
		canonical = c
		m.usedAliases[slug] = c
	}
	if m.players[canonical] == nil {
		m.players[canonical] = &playerFacts{}
	}
	return "player:" + canonical
}

func (m *mapper) seen(slug, name string, image *string) {
	f := m.players[strings.TrimPrefix(m.player(slug), "player:")]
	if name != "" {
		f.name = name
	}
	if image != nil && *image != "" {
		f.image = image
	}
}

func (m *mapper) mapTeams() error {
	for _, d := range sortedByKey(m.snap.MatchDetails) {
		for _, t := range []TeamRef{d.TeamA, d.TeamB} {
			if t.Slug == "" {
				continue
			}
			if prev, ok := m.slugByName[t.Name]; ok && prev != t.Slug {
				m.warn("team %s has the slugs %s and %s; %s used", t.Name, prev, t.Slug, prev)
				continue
			}
			m.slugByName[t.Name] = t.Slug
		}
	}
	addLogo := func(name string, logo *string) {
		if logo != nil && *logo != "" && m.logoByName[name] == "" {
			m.logoByName[name] = *logo
		}
	}
	for _, d := range sortedByKey(m.snap.MatchDetails) {
		addLogo(d.TeamA.Name, d.TeamA.LogoSlug)
		addLogo(d.TeamB.Name, d.TeamB.LogoSlug)
	}
	for _, l := range m.snap.Matches {
		addLogo(l.TeamA, l.LogoA)
		addLogo(l.TeamB, l.LogoB)
	}
	for _, s := range m.snap.Seasons {
		for _, div := range []int{1, 2} {
			if st := m.snap.Standings[s][div]; st != nil {
				for _, r := range st.Rows {
					addLogo(r.Team, r.LogoSlug)
				}
			}
		}
	}

	for _, t := range m.snap.Teams {
		if string(t.Division) == demoDivision {
			m.demoTeams[t.Name] = true
			m.warn("team:%d %s skipped (division %s)", t.ID, t.Name, demoDivision)
			continue
		}
		logo := ""
		if t.LogoSlug != nil {
			logo = *t.LogoSlug
		}
		if logo == "" {
			logo = m.logoByName[t.Name]
		}
		m.logoByName[t.Name] = logo
		scale := t.LogoScale
		if scale <= 0 {
			scale = 1
		}
		row := &TeamRow{SourceID: fmt.Sprintf("team:%d", t.ID), Slug: m.teamSlug(t.Name), Name: t.Name,
			Short: t.Short, LogoScale: scale, Active: bool(t.Active), SortOrder: t.SortOrder}
		if m.teams[t.Name] != nil {
			return fmt.Errorf("team %q listed twice in /api/teams", t.Name)
		}
		m.teams[t.Name] = row
		m.teamBySource[row.SourceID] = row
		m.teamOrder[row.SourceID] = t.ID
	}
	return nil
}

func (m *mapper) teamSlug(name string) string {
	if s := m.slugByName[name]; s != "" {
		return s
	}
	return TeamSlug(name)
}

// team returns the team's source_id, adding a team the source only names.
func (m *mapper) team(name string) string {
	if t := m.teams[name]; t != nil {
		return t.SourceID
	}
	sourceID := "team:name:" + name
	m.teams[name] = &TeamRow{SourceID: sourceID, Slug: m.teamSlug(name), Name: name, LogoScale: 1}
	m.teamBySource[sourceID] = m.teams[name]
	m.warn("%s is not in /api/teams, imported by name as inactive", sourceID)
	return sourceID
}

func (m *mapper) seasonTeam(season int64, team string, division int, qualifier bool, why string) {
	key := seasonTeamKey{season, team}
	if m.seasonTeams[key] != nil {
		return
	}
	if why != "" {
		m.warn("%s is in no table of season %d (%s), placed in division %d", team, season, why, division)
	}
	m.seasonTeams[key] = &SeasonTeamRow{SeasonID: season, TeamSourceID: team, Division: division, IsQualifier: qualifier}
}

func (m *mapper) regularMatchday(l MatchListing) (string, bool) {
	if l.StageLabel != nil && *l.StageLabel != "" {
		return "", false
	}
	no, ok := l.Spieltag.Int()
	if !ok {
		return "", false
	}
	return fmt.Sprintf("matchday:%d:%d", l.Season, no), true
}

func (m *mapper) mapMatchdays() {
	seasons := map[int]bool{}
	for _, s := range m.snap.Seasons {
		seasons[s] = true
	}
	add := func(season, no int) *MatchdayRow {
		id := fmt.Sprintf("matchday:%d:%d", season, no)
		if m.matchdays[id] == nil {
			m.matchdays[id] = &MatchdayRow{SourceID: id, SeasonID: int64(season), No: no}
		}
		return m.matchdays[id]
	}

	matchDates := map[string][]string{}
	for _, l := range m.snap.Matches {
		id, ok := m.regularMatchday(l)
		if !ok || !seasons[l.Season] {
			continue
		}
		no, _ := l.Spieltag.Int()
		if no <= 0 {
			continue
		}
		add(l.Season, no)
		if l.MatchDate != nil {
			if t, err := parseOriginalTime(*l.MatchDate); err == nil {
				matchDates[id] = append(matchDates[id], t.In(originalZone).Format(time.DateOnly))
			}
		}
	}

	entries := map[string]int{}
	for _, e := range m.snap.Calendar {
		no, ok := e.Spieltag.Int()
		if e.Type != "matchday" || e.Season == nil || !seasons[*e.Season] || !ok || no <= 0 {
			continue
		}
		md := add(*e.Season, no)
		entries[md.SourceID]++
		from := dateOnly(e.Date)
		to := from
		if e.EndDate != nil && *e.EndDate != "" {
			to = dateOnly(*e.EndDate)
		}
		if md.DateFrom == nil || from < *md.DateFrom {
			md.DateFrom = &from
		}
		if md.DateTo == nil || to > *md.DateTo {
			md.DateTo = &to
		}
	}

	for _, s := range m.snap.Seasons {
		st := m.snap.Stats[s]
		if st == nil {
			continue
		}
		sets := slices.SortedFunc(slices.Values(st.AvailableSets), func(a, b SetSpieltage) int { return a.SetNumber - b.SetNumber })
		for _, set := range sets {
			for _, no := range set.Spieltage {
				if no <= 0 {
					continue
				}
				md := add(s, no)
				if md.SetNo != nil {
					if *md.SetNo != set.SetNumber {
						m.warn("%s is in sets %d and %d; set %d used", md.SourceID, *md.SetNo, set.SetNumber, *md.SetNo)
					}
					continue
				}
				n := set.SetNumber
				md.SetNo = &n
			}
		}
	}

	for id, md := range m.matchdays {
		switch n := entries[id]; {
		case n > 1:
			m.warn("%s has %d calendar entries, merged", id, n)
		case n == 0:
			dates := matchDates[id]
			if len(dates) == 0 {
				m.warn("%s is not in the calendar and its matches have no dates", id)
				continue
			}
			from, to := slices.Min(dates), slices.Max(dates)
			md.DateFrom, md.DateTo = &from, &to
			m.warn("%s is not in the calendar, dated by its matches", id)
		}
	}
}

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

func (m *mapper) mapSeasons() {
	for _, s := range m.snap.Seasons {
		row := SeasonRow{ID: int64(s), SourceID: fmt.Sprintf("season:%d", s), Name: fmt.Sprintf("Saison %d", s),
			IsCurrent: s == m.snap.CurrentSeason, PlayoffDivisions: 2, DirectMoves: 2,
			StartElo: 1200, KFactor: 32, EloIncludesPlayoffs: true}
		if s <= m.opt.OldRulesThrough {
			row.PlayoffDivisions, row.DirectMoves = 1, 1
		}
		if elo := m.snap.Elo[s]; elo != nil {
			if elo.StartElo > 0 {
				row.StartElo = elo.StartElo
			}
			if elo.KFactor > 0 {
				row.KFactor = elo.KFactor
			}
			row.EloIncludesPlayoffs = elo.IncludesPlayoffs
			if len(elo.Prizes) > 0 {
				b, _ := json.Marshal(elo.Prizes)
				prizes := string(b)
				row.EloPrizes = &prizes
			}
		} else {
			m.warn("%s has no ELO list, default ELO settings used", row.SourceID)
		}
		for _, md := range m.matchdays {
			if md.SeasonID == row.ID && md.DateFrom != nil && (row.StartsOn == nil || *md.DateFrom < *row.StartsOn) {
				row.StartsOn = md.DateFrom
			}
		}
		m.plan.Seasons = append(m.plan.Seasons, row)
	}
}

func (m *mapper) mapStandings() {
	for _, s := range m.snap.Seasons {
		for _, div := range []int{1, 2} {
			st := m.snap.Standings[s][div]
			if st == nil {
				continue
			}
			for _, r := range st.Rows {
				if m.demoTeams[r.Team] {
					continue
				}
				team := m.team(r.Team)
				if prev := m.seasonTeams[seasonTeamKey{int64(s), team}]; prev != nil && prev.Division != div {
					m.warn("%s is in the tables of divisions %d and %d in season %d", team, prev.Division, div, s)
				}
				m.seasonTeam(int64(s), team, div, false, "")
			}
		}
	}
}

func (m *mapper) mapMatches() error {
	seasons := map[int]bool{}
	for _, s := range m.snap.Seasons {
		seasons[s] = true
	}
	var unplayedWithoutDetail, undated []string
	listings := slices.SortedFunc(slices.Values(m.snap.Matches), func(a, b MatchListing) int { return a.ID - b.ID })
	for _, l := range listings {
		sourceID := fmt.Sprintf("match:%d", l.ID)
		d := m.snap.MatchDetails[l.ID]
		if string(l.Division) == demoDivision || m.demoTeams[l.TeamA] || m.demoTeams[l.TeamB] {
			m.skippedMatches[l.ID] = true
			m.warn("%s skipped (a %s match)", sourceID, demoDivision)
			continue
		}
		if !seasons[l.Season] {
			return fmt.Errorf("%s: season %d is not in the season list", sourceID, l.Season)
		}
		row := MatchRow{ID: int64(l.ID), SourceID: sourceID, SeasonID: int64(l.Season), Stage: "regular",
			Published: l.Published, HasResult: l.HasResult, Featured: l.Featured}

		if l.StageLabel != nil && *l.StageLabel != "" {
			stage, ok := stageByLabel[*l.StageLabel]
			if !ok {
				return fmt.Errorf("%s: unknown stage %q", sourceID, *l.StageLabel)
			}
			row.Stage = stage
		} else {
			md, ok := m.regularMatchday(l)
			if !ok || m.matchdays[md] == nil {
				return fmt.Errorf("%s: no matchday in spieltag %q", sourceID, l.Spieltag)
			}
			row.MatchdaySourceID = &md
		}

		nameA, nameB := l.TeamA, l.TeamB
		switch {
		case d == nil && !l.HasResult:
			unplayedWithoutDetail = append(unplayedWithoutDetail, sourceID)
		case d == nil:
			m.warn("%s has a result but no detail, imported from the list without tables", sourceID)
		default:
			nameA, nameB = d.TeamA.Name, d.TeamB.Name
			switch {
			case nameA == l.TeamA && nameB == l.TeamB:
			case nameA == l.TeamB && nameB == l.TeamA:
				m.warn("%s sides differ between list and detail; the detail's used", sourceID)
			default:
				m.warn("%s teams differ between list (%s – %s) and detail (%s – %s); the detail's used",
					sourceID, l.TeamA, l.TeamB, nameA, nameB)
			}
		}
		if nameA == nameB {
			return fmt.Errorf("%s: %s plays itself", sourceID, nameA)
		}
		row.TeamASourceID, row.TeamBSourceID = m.team(nameA), m.team(nameB)
		division, ok := l.Division.DivisionNo()
		if !ok {
			division = 2
		}
		m.seasonTeam(row.SeasonID, row.TeamASourceID, division, false, sourceID)
		m.seasonTeam(row.SeasonID, row.TeamBSourceID, division, false, sourceID)

		date := l.MatchDate
		if (date == nil || *date == "") && d != nil {
			date = d.MatchDate
		}
		if date == nil || *date == "" {
			undated = append(undated, sourceID)
		} else if t, err := parseOriginalTime(*date); err != nil {
			m.warn("%s has an unreadable date %q", sourceID, *date)
		} else {
			row.ScheduledAt = utcString(t)
		}
		stream := l.StreamURL
		if (stream == nil || *stream == "") && d != nil {
			stream = d.StreamURL
		}
		if stream != nil && *stream != "" {
			row.StreamURL = stream
		}
		if l.IsLive || d != nil && d.IsLive {
			m.warn("%s is live on the original, imported as not live", sourceID)
		}
		if err := m.addMatch(l.ID, row, d); err != nil {
			return err
		}
		if l.HasResult {
			winsA, winsB := l.WinsA, l.WinsB
			if nameA == l.TeamB || nameB == l.TeamA {
				winsA, winsB = winsB, winsA
			}
			scoreUnlessTablesTell(&m.plan.Matches[m.matchIndex[l.ID]], winsA, winsB)
		}
	}
	if len(unplayedWithoutDetail) > 0 {
		m.warn("%d unplayed matches have no detail, imported from the list without tables: %s",
			len(unplayedWithoutDetail), strings.Join(unplayedWithoutDetail, ", "))
	}
	if len(undated) > 0 {
		m.warn("%d matches have no date: %s", len(undated), strings.Join(undated, ", "))
	}
	return nil
}

// addMatch appends row with the tables of d, a match with the original's id.
func (m *mapper) addMatch(id int, row MatchRow, d *MatchDetail) error {
	if d != nil && d.Mode != "preview" {
		tables, err := m.mapTables(row, d)
		if err != nil {
			return err
		}
		row.Tables = tables
	}
	if row.HasResult && d != nil {
		regular := 0
		for _, t := range row.Tables {
			if t.TableNo <= 3 {
				regular++
			}
		}
		if regular < 3 {
			m.warn("%s has %d of 3 tables recorded", row.SourceID, regular)
		}
	}
	m.matchIndex[id] = len(m.plan.Matches)
	m.plan.Matches = append(m.plan.Matches, row)
	return nil
}

// scoreUnlessTablesTell sets the match's score if its games don't add up to
// it, since the store counts the games otherwise.
func scoreUnlessTablesTell(row *MatchRow, winsA, winsB int) {
	a, b := 0, 0
	for _, t := range row.Tables {
		for _, g := range t.Games {
			switch g.Winner {
			case "a":
				a++
			case "b":
				b++
			}
		}
	}
	if a != winsA || b != winsB {
		row.ScoreA, row.ScoreB = &winsA, &winsB
	}
}

// relegationMatch is a postseason relegation entry with the detail of the
// match it was played as, if the original has one.
type relegationMatch struct {
	season int
	rel    Relegation
	id     int
	detail *MatchDetail
	// Details of the two teams not joined because a date is missing and the
	// pair has more than one relegation or detail.
	undated []int
}

const relegationDateSlack = 14 * 24 * time.Hour

// joinRelegations pairs every relegation entry with an unlisted match detail of
// the same two teams, the one closest to its date. Without a date to compare, a
// detail joins only if it and the entry are the pair's only ones in every
// season. The details nothing pairs with are returned by id.
func joinRelegations(snap *Snapshot) ([]relegationMatch, []int) {
	listed := map[int]bool{}
	for _, l := range snap.Matches {
		listed[l.ID] = true
	}
	free := map[int]bool{}
	for id := range snap.MatchDetails {
		if !listed[id] {
			free[id] = true
		}
	}
	pair := func(a, b string) [2]string {
		if a > b {
			a, b = b, a
		}
		return [2]string{a, b}
	}
	detailsOfPair, relegationsOfPair := map[[2]string]int{}, map[[2]string]int{}
	for id := range free {
		d := snap.MatchDetails[id]
		detailsOfPair[pair(d.TeamA.Name, d.TeamB.Name)]++
	}
	for _, s := range snap.Seasons {
		if post := snap.Postseason[s]; post != nil {
			for _, r := range post.Relegation {
				relegationsOfPair[pair(r.TeamA, r.TeamB)]++
			}
		}
	}
	var out []relegationMatch
	for _, s := range snap.Seasons {
		post := snap.Postseason[s]
		if post == nil {
			continue
		}
		for _, r := range post.Relegation {
			rm := relegationMatch{season: s, rel: r}
			key := pair(r.TeamA, r.TeamB)
			best := time.Duration(-1)
			for _, id := range slices.Sorted(maps.Keys(free)) {
				d := snap.MatchDetails[id]
				if pair(d.TeamA.Name, d.TeamB.Name) != key {
					continue
				}
				var gap time.Duration
				if r.ScheduledAt == nil || d.MatchDate == nil {
					if detailsOfPair[key] != 1 || relegationsOfPair[key] != 1 {
						rm.undated = append(rm.undated, id)
						continue
					}
				} else {
					t, err := parseOriginalTime(*d.MatchDate)
					if err != nil {
						continue
					}
					gap = t.Sub(time.UnixMilli(*r.ScheduledAt)).Abs()
					if gap > relegationDateSlack {
						continue
					}
				}
				if best < 0 || gap < best {
					best, rm.id, rm.detail = gap, id, d
				}
			}
			if rm.detail != nil {
				delete(free, rm.id)
			}
			out = append(out, rm)
		}
	}
	return out, slices.Sorted(maps.Keys(free))
}

func (m *mapper) mapTables(match MatchRow, d *MatchDetail) ([]PairingRow, error) {
	var lineups [2][]lineupEntry
	var out []PairingRow
	seen := map[int]bool{}
	for _, t := range d.Tables {
		where := fmt.Sprintf("%s table %d", match.SourceID, t.Tisch)
		if t.Tisch < 1 || seen[t.Tisch] {
			return nil, fmt.Errorf("%s: bad or repeated table number", where)
		}
		seen[t.Tisch] = true
		if t.IsDecider != (t.Tisch > 3) {
			m.warn("%s: isDecider is %v", where, t.IsDecider)
		}
		emptySide := func(s TableSide) bool { return (s.PlayerSlug == nil || *s.PlayerSlug == "") && s.Player == "" }
		if emptySide(t.A) && emptySide(t.B) && len(t.Games) == 0 {
			continue
		}
		p := PairingRow{TableNo: t.Tisch}
		for i, side := range []TableSide{t.A, t.B} {
			var player, ink *string
			if side.PlayerSlug != nil && *side.PlayerSlug != "" {
				sid := m.player(*side.PlayerSlug)
				player = &sid
				lineups[i] = append(lineups[i], lineupEntry{sid, side.Player})
			} else if side.Player != "" {
				m.warn("%s: %s has no slug, the side stays empty", where, side.Player)
			}
			if side.Ink != nil && *side.Ink != "" {
				if combo, ok := m.combo(where, strings.Split(*side.Ink, "_")); ok {
					ink = &combo
				}
			}
			if i == 0 {
				p.PlayerASourceID, p.InkA = player, ink
			} else {
				p.PlayerBSourceID, p.InkB = player, ink
			}
		}
		for _, g := range t.Games {
			if g.GameNumber < 1 || g.GameNumber > 2 {
				return nil, fmt.Errorf("%s: game number %d", where, g.GameNumber)
			}
			game := GameRow{GameNo: g.GameNumber, Overtime: g.Overtime}
			switch g.Winner {
			case "A":
				game.Winner = "a"
			case "B":
				game.Winner = "b"
			case "D":
				game.Winner = "draw"
				if !g.Overtime {
					m.warn("%s game %d: a draw without overtime, imported as overtime", where, g.GameNumber)
					game.Overtime = true
				}
			default:
				return nil, fmt.Errorf("%s game %d: unknown winner %q", where, g.GameNumber, g.Winner)
			}
			p.Games = append(p.Games, game)
		}
		slices.SortFunc(p.Games, func(a, b GameRow) int { return a.GameNo - b.GameNo })
		for i := 1; i < len(p.Games); i++ {
			if p.Games[i].GameNo == p.Games[i-1].GameNo {
				return nil, fmt.Errorf("%s: game %d repeated", where, p.Games[i].GameNo)
			}
		}
		if len(p.Games) == 1 && t.Tisch <= 3 {
			m.warn("%s has 1 game", where)
		}
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b PairingRow) int { return a.TableNo - b.TableNo })
	m.lineups[int(match.ID)] = lineups
	return out, nil
}

func (m *mapper) combo(where string, inks []string) (string, bool) {
	parts := make([]string, 0, len(inks))
	for _, ink := range inks {
		ink = strings.ToLower(strings.TrimSpace(ink))
		if !knownInks[ink] {
			m.warn("%s: unknown ink %q", where, ink)
			return "", false
		}
		parts = append(parts, ink)
	}
	if len(parts) == 0 {
		return "", false
	}
	return league.Combo(strings.Join(parts, "_")), true
}

func (m *mapper) mapRelegations() error {
	for _, rm := range m.relegations {
		r, d := rm.rel, rm.detail
		row := MatchRow{SourceID: fmt.Sprintf("relegation:%d:%d", rm.season, r.ID), SeasonID: int64(rm.season), Stage: r.Type, Published: true}
		for _, id := range rm.undated {
			m.warn("%s has no date to tell match:%d from other matches of the two teams, not joined", row.SourceID, id)
		}
		if r.Type != "div1_relegation" && r.Type != "qualifier_relegation" {
			return fmt.Errorf("%s: unknown relegation type %q", row.SourceID, r.Type)
		}
		nameA, nameB := r.TeamA, r.TeamB
		if d != nil {
			nameA, nameB = d.TeamA.Name, d.TeamB.Name
			if nameA != r.TeamA {
				m.warn("%s sides differ between postseason and match:%d; the match's used", row.SourceID, rm.id)
			}
		}
		if nameA == nameB {
			return fmt.Errorf("%s: %s plays itself", row.SourceID, nameA)
		}
		row.TeamASourceID, row.TeamBSourceID = m.team(nameA), m.team(nameB)
		for _, team := range []string{row.TeamASourceID, row.TeamBSourceID} {
			if r.Type == "qualifier_relegation" {
				m.seasonTeam(row.SeasonID, team, 2, true, "")
			} else {
				m.seasonTeam(row.SeasonID, team, 2, false, row.SourceID)
			}
		}
		if r.ScheduledAt != nil {
			row.ScheduledAt = utcString(time.UnixMilli(*r.ScheduledAt))
		}
		winner := ""
		if r.Winner != nil {
			winner = *r.Winner
		}
		if winner != "" && winner != "A" && winner != "B" {
			return fmt.Errorf("%s: unknown winner %q", row.SourceID, winner)
		}
		row.HasResult = winner != ""

		if d == nil {
			one, zero := 1, 0
			switch winner {
			case "A":
				row.ScoreA, row.ScoreB = &one, &zero
			case "B":
				row.ScoreA, row.ScoreB = &zero, &one
			}
			if row.HasResult {
				m.warn("%s has no match detail, imported with a %d:%d score", row.SourceID, *row.ScoreA, *row.ScoreB)
			}
			m.plan.Matches = append(m.plan.Matches, row)
			continue
		}

		row.ID = int64(rm.id)
		if d.MatchDate != nil && *d.MatchDate != "" {
			if t, err := parseOriginalTime(*d.MatchDate); err == nil {
				row.ScheduledAt = utcString(t)
			}
		}
		if d.StreamURL != nil && *d.StreamURL != "" {
			row.StreamURL = d.StreamURL
		}
		if d.IsLive {
			m.warn("%s is live on the original, imported as not live", row.SourceID)
		}
		if row.HasResult {
			winnerTeam := r.TeamA
			if winner == "B" {
				winnerTeam = r.TeamB
			}
			if d.ScoreA > d.ScoreB && winnerTeam != nameA || d.ScoreB > d.ScoreA && winnerTeam != nameB || d.ScoreA == d.ScoreB {
				m.warn("%s: %s won by the postseason but match:%d ends %d:%d", row.SourceID, winnerTeam, rm.id, d.ScoreA, d.ScoreB)
			}
		}
		if err := m.addMatch(rm.id, row, d); err != nil {
			return err
		}
	}
	return nil
}

func (m *mapper) mapRosters() error {
	for _, s := range m.snap.Seasons {
		elo := m.snap.Elo[s]
		if elo == nil {
			continue
		}
		season := int64(s)
		for _, div := range elo.Divisions {
			for _, p := range div.Players {
				if m.demoTeams[p.TeamName] {
					continue
				}
				if p.Slug == "" {
					m.warn("season:%d: %s has no slug, not imported", s, p.Name)
					continue
				}
				player, team := m.player(p.Slug), m.team(p.TeamName)
				if no, ok := p.Division.DivisionNo(); ok {
					m.seasonTeam(season, team, no, false, "ELO list")
				} else if no, ok := div.Division.DivisionNo(); ok {
					m.seasonTeam(season, team, no, false, "ELO list")
				}
				key := seasonTeamKey{season, team}
				m.rosterNames[key] = append(m.rosterNames[key], lineupEntry{player, p.Name})
				if prev := m.rosters[rosterKey{season, player}]; prev != nil {
					if prev.TeamSourceID != team {
						m.warn("%s is on %s and %s in season %d; %s kept", player, prev.TeamSourceID, team, s, prev.TeamSourceID)
					}
					continue
				}
				m.rosters[rosterKey{season, player}] = &RosterRow{SeasonID: season, PlayerSourceID: player, TeamSourceID: team, Role: "player"}
			}
		}
	}

	current := int64(m.snap.CurrentSeason)
	for _, slug := range slices.Sorted(maps.Keys(m.snap.TeamPages)) {
		page := m.snap.TeamPages[slug]
		if page.Captain == nil || page.Captain.Name == "" || m.demoTeams[page.Team.Name] {
			continue
		}
		team := m.team(page.Team.Name)
		captain := ""
		for _, e := range m.rosterNames[seasonTeamKey{current, team}] {
			if foldName(e.name) == foldName(page.Captain.Name) {
				captain = e.player
				break
			}
		}
		r := m.rosters[rosterKey{current, captain}]
		if captain == "" || r == nil || r.TeamSourceID != team {
			m.warn("%s: captain %s is not on the season %d roster", team, page.Captain.Name, current)
			continue
		}
		r.Role = "captain"
	}

	for _, match := range m.plan.Matches {
		for _, t := range match.Tables {
			for i, p := range []*string{t.PlayerASourceID, t.PlayerBSourceID} {
				team := match.TeamASourceID
				if i == 1 {
					team = match.TeamBSourceID
				}
				// A qualifier team has no roster on the original: its players only play.
				if st := m.seasonTeams[seasonTeamKey{match.SeasonID, team}]; st != nil && st.IsQualifier {
					continue
				}
				if p != nil && m.rosters[rosterKey{match.SeasonID, *p}] == nil {
					m.warn("%s table %d: %s is not on season %d's roster",
						match.SourceID, t.TableNo, strings.TrimPrefix(*p, "player:"), match.SeasonID)
				}
			}
		}
	}
	return nil
}

type deckSide struct {
	match int
	side  int
}

type placedDeck struct {
	listing DeckListing
	match   *MatchRow
	team    string
	side    int
	slot    int
	inks    string
	player  string
}

func (m *mapper) mapDecks() error {
	listings := slices.SortedFunc(slices.Values(m.snap.Decks), func(a, b DeckListing) int { return a.ID - b.ID })
	var placed []*placedDeck
	unslotted := map[deckSide][]*placedDeck{}
	maxSlot := map[deckSide]int{}
	for _, l := range listings {
		sourceID := fmt.Sprintf("deck:%d", l.ID)
		if m.skippedMatches[l.MatchID] {
			m.warn("%s skipped with match:%d", sourceID, l.MatchID)
			continue
		}
		i, ok := m.matchIndex[l.MatchID]
		if !ok {
			return fmt.Errorf("%s: match:%d is not imported", sourceID, l.MatchID)
		}
		match := &m.plan.Matches[i]
		team, side, err := m.deckTeam(sourceID, l.Team, match)
		if err != nil {
			return err
		}

		detail := m.snap.MatchDetails[l.MatchID]
		if detail == nil {
			return fmt.Errorf("%s: %s has no detail to take the slot from", sourceID, match.SourceID)
		}
		pd := &placedDeck{listing: l, match: match, team: team, side: side}
		inks := l.Inks
		if full := m.snap.DeckDetails[l.ID]; full != nil {
			inks = full.Inks
		}
		combo, ok := m.combo(sourceID, inks)
		if !ok {
			return fmt.Errorf("%s: inks %v can't be mapped", sourceID, inks)
		}
		pd.inks = combo
		for s, decks := range [][]MatchDeck{detail.Decks.A, detail.Decks.B} {
			for _, md := range decks {
				if s == side {
					maxSlot[deckSide{l.MatchID, side}] = max(maxSlot[deckSide{l.MatchID, side}], md.SlotIndex)
				}
				if id, ok := md.DeckID(); ok && id == l.ID {
					if s != side {
						return fmt.Errorf("%s: on the other side of %s than %s", sourceID, match.SourceID, l.Team)
					}
					pd.slot = md.SlotIndex
				}
			}
		}
		if pd.slot < 1 {
			unslotted[deckSide{l.MatchID, side}] = append(unslotted[deckSide{l.MatchID, side}], pd)
		}
		placed = append(placed, pd)
	}
	for _, key := range slices.SortedFunc(maps.Keys(unslotted), func(a, b deckSide) int {
		return cmp.Or(cmp.Compare(a.match, b.match), cmp.Compare(a.side, b.side))
	}) {
		var ids []string
		for i, pd := range unslotted[key] {
			pd.slot = maxSlot[key] + i + 1
			ids = append(ids, strconv.Itoa(pd.listing.ID))
		}
		m.warn("match:%d lists no slot for decks %s, slotted by deck id", key.match, strings.Join(ids, ", "))
	}

	if err := m.deckPlayers(placed); err != nil {
		return err
	}
	for _, pd := range placed {
		if err := m.addDeck(pd); err != nil {
			return err
		}
	}
	return nil
}

// deckTeam finds the side of match the deck listing's team plays on. The
// listing may still carry a team's old name, such as "Battle-Bear" for Battle
// Bears, whose logo slug is battle-bear.
func (m *mapper) deckTeam(sourceID, name string, match *MatchRow) (string, int, error) {
	sides := []string{match.TeamASourceID, match.TeamBSourceID}
	if t := m.teams[name]; t != nil {
		if side := slices.Index(sides, t.SourceID); side >= 0 {
			return t.SourceID, side, nil
		}
		return "", 0, fmt.Errorf("%s: team %s does not play in %s", sourceID, name, match.SourceID)
	}
	slug := TeamSlug(name)
	found := -1
	for side, team := range sides {
		t := m.teamBySource[team]
		if foldName(t.Name) == foldName(name) || t.Slug == slug || m.logoByName[t.Name] == slug {
			if found >= 0 {
				return "", 0, fmt.Errorf("%s: team %s could be either side of %s", sourceID, name, match.SourceID)
			}
			found = side
		}
	}
	if found < 0 {
		return "", 0, fmt.Errorf("%s: team %s does not play in %s", sourceID, name, match.SourceID)
	}
	t := m.teamBySource[sides[found]]
	m.warn("%s names team %s, taken as %s", sourceID, name, t.Name)
	return t.SourceID, found, nil
}

// deckPlayers finds who played each deck: the lineup player of the name the
// deck was submitted under; else, as a teammate may have submitted it, the one
// seat of its side no other deck claims (the seat with the deck's inks if there
// are several); else the roster player of that name, for a match without tables.
func (m *mapper) deckPlayers(placed []*placedDeck) error {
	claimed := map[deckSide]map[string]bool{}
	for _, pd := range placed {
		key := deckSide{pd.listing.MatchID, pd.side}
		for _, e := range m.lineups[key.match][key.side] {
			if foldName(e.name) == foldName(pd.listing.Player) {
				pd.player = e.player
				break
			}
		}
		if claimed[key] == nil {
			claimed[key] = map[string]bool{}
		}
		if pd.player != "" {
			claimed[key][pd.player] = true
		}
	}
	for _, pd := range placed {
		if pd.player != "" {
			continue
		}
		l, key := pd.listing, deckSide{pd.listing.MatchID, pd.side}
		var free, sameInks []string
		otherInks := map[string]bool{}
		for _, t := range pd.match.Tables {
			seat, ink := t.PlayerASourceID, t.InkA
			if pd.side == 1 {
				seat, ink = t.PlayerBSourceID, t.InkB
			}
			if seat == nil || claimed[key][*seat] || slices.Contains(free, *seat) {
				continue
			}
			free = append(free, *seat)
			switch {
			case ink == nil:
			case *ink == pd.inks:
				sameInks = append(sameInks, *seat)
			default:
				otherInks[*seat] = true
			}
		}
		switch {
		case len(free) == 1 && otherInks[free[0]]:
			m.warn("deck:%d: the only free seat, %s, played other inks; not attached", l.ID, strings.TrimPrefix(free[0], "player:"))
		case len(free) == 1:
			pd.player = free[0]
		case len(sameInks) == 1:
			pd.player = sameInks[0]
		}
		if pd.player != "" {
			claimed[key][pd.player] = true
			m.warn("deck:%d was submitted by %s, taken as played by %s", l.ID, l.Player, strings.TrimPrefix(pd.player, "player:"))
			continue
		}
		for _, e := range m.rosterNames[seasonTeamKey{pd.match.SeasonID, pd.team}] {
			if foldName(e.name) == foldName(l.Player) {
				pd.player = e.player
				break
			}
		}
		if pd.player == "" {
			return fmt.Errorf("deck:%d: player %s is neither in the lineup nor on the roster of %s", l.ID, l.Player, l.Team)
		}
	}
	return nil
}

func (m *mapper) addDeck(pd *placedDeck) error {
	l, match, team, side, slot, player := pd.listing, pd.match, pd.team, pd.side, pd.slot, pd.player
	sourceID := fmt.Sprintf("deck:%d", l.ID)
	deck := DeckRow{ID: int64(l.ID), SourceID: sourceID, MatchID: match.ID, TeamSourceID: team, Slot: slot,
		PlayerSourceID: player, Name: l.DeckName, Inks: pd.inks}
	if full := m.snap.DeckDetails[l.ID]; full != nil {
		deck.Name = full.DeckName
		var lines []string
		for _, g := range full.Groups {
			for _, c := range g.Cards {
				lines = append(lines, fmt.Sprintf("%d %s", c.Count, c.Name))
			}
		}
		deck.List = strings.Join(lines, "\n")
	} else {
		m.warn("%s has no deck page, imported without a list", sourceID)
	}
	if deck.Name != nil && *deck.Name == "" {
		deck.Name = nil
	}

	linked := false
	for ti := range match.Tables {
		t := &match.Tables[ti]
		seat, link := t.PlayerASourceID, &t.DeckA
		if side == 1 {
			seat, link = t.PlayerBSourceID, &t.DeckB
		}
		if seat == nil || *seat != player {
			continue
		}
		if *link != nil {
			m.warn("%s table %d: decks %d and %d for one seat; %d kept", match.SourceID, t.TableNo, **link, l.ID, **link)
			continue
		}
		id := deck.ID
		*link = &id
		linked = true
	}
	if !linked && len(match.Tables) > 0 {
		m.warn("%s: %s sits at no table of %s", sourceID, l.Player, match.SourceID)
	}
	m.plan.Decks = append(m.plan.Decks, deck)
	return nil
}

func (m *mapper) mapPlayers() {
	for _, slug := range slices.Sorted(maps.Keys(m.snap.PlayerPages)) {
		page := m.snap.PlayerPages[slug]
		if _, ok := m.players[m.canonical(slug)]; !ok {
			continue
		}
		m.seen(slug, page.Player.Name, page.Player.ImageURL)
	}
	for _, s := range m.snap.Seasons {
		for _, id := range slices.Sorted(maps.Keys(m.matchIndex)) {
			d := m.snap.MatchDetails[id]
			if m.plan.Matches[m.matchIndex[id]].SeasonID != int64(s) || d == nil || d.Mode == "preview" {
				continue
			}
			for _, t := range d.Tables {
				for _, side := range []TableSide{t.A, t.B} {
					if side.PlayerSlug != nil && *side.PlayerSlug != "" {
						m.seen(*side.PlayerSlug, side.Player, side.ImageURL)
					}
				}
			}
		}
		if elo := m.snap.Elo[s]; elo != nil {
			for _, div := range elo.Divisions {
				for _, p := range div.Players {
					if p.Slug != "" && !m.demoTeams[p.TeamName] {
						m.seen(p.Slug, p.Name, p.ImageURL)
					}
				}
			}
		}
	}
	for _, p := range m.snap.PlayerIndex {
		if p.Slug != "" {
			m.seen(p.Slug, p.Name, p.ImageURL)
		}
	}

	for _, slug := range slices.Sorted(maps.Keys(m.players)) {
		f := m.players[slug]
		sources := []string{slug}
		for alias, c := range m.usedAliases {
			if c == slug {
				sources = append(sources, alias)
			}
		}
		slices.Sort(sources[1:])
		hasPage := false
		for _, s := range sources {
			if page := m.snap.PlayerPages[s]; page != nil {
				hasPage = true
				if f.nickname == nil && page.Player.Nickname != nil && *page.Player.Nickname != "" {
					f.nickname = page.Player.Nickname
				}
			}
		}
		if !hasPage {
			m.warn("player:%s has no player page, imported without a nickname", slug)
		}
		if f.name == "" {
			f.name = slug
			m.warn("player:%s has no name, its slug used", slug)
		}
		sourceID := "player:" + slug
		m.plan.Players = append(m.plan.Players, PlayerRow{SourceID: sourceID, Slug: slug, Name: f.name, Nickname: f.nickname})
		if f.image != nil {
			m.plan.Files = append(m.plan.Files, FileRow{Kind: FilePhoto, OwnerSourceID: sourceID, URL: *f.image})
		}
	}
}

func (m *mapper) canonical(slug string) string {
	if c, ok := m.aliases[slug]; ok {
		return c
	}
	return slug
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
