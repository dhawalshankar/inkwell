package importer

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"inkwell/internal/store"
)

const maxRounds = 15

// mapTournament maps the original's qualifier once it is complete. One the
// import can't represent exactly is skipped with a warning, before any team
// of its is added.
func (m *mapper) mapTournament() {
	q := m.snap.Tournament
	if q == nil || q.Tournament == nil {
		return
	}
	info := q.Tournament
	sourceID := fmt.Sprintf("tournament:%d", info.ID)
	if info.Status != "complete" {
		m.warn("%s %s is %s, not complete: skipped", sourceID, info.Name, info.Status)
		return
	}
	row, teams, problem := m.tournament(sourceID, q)
	if problem != "" {
		m.warn("%s: %s: skipped", sourceID, problem)
		return
	}
	for i, p := range row.Participants {
		row.Participants[i].TeamSourceID = m.participantTeam(sourceID, teams[p.OriginalID])
	}
	team := map[int]string{}
	for _, p := range row.Participants {
		team[p.OriginalID] = p.TeamSourceID
	}
	for _, r := range q.Rounds {
		for _, p := range r.Pairings {
			pr := TPairingRow{Round: r.Round, TableNo: p.Table, TeamASourceID: team[p.AParticipantID],
				GamesA: p.AGameWins, GamesB: p.BGameWins, IntentionalDraw: bool(p.IntentionalDraw)}
			if p.BParticipantID == nil {
				pr.GamesA, pr.GamesB, pr.IntentionalDraw = store.GamesPerMatch, 0, false
			} else {
				b := team[*p.BParticipantID]
				pr.TeamBSourceID = &b
			}
			row.Pairings = append(row.Pairings, pr)
		}
	}
	slices.SortStableFunc(row.Pairings, func(a, b TPairingRow) int {
		return cmp.Or(cmp.Compare(a.Round, b.Round), boolOrder(a.TableNo == nil)-boolOrder(b.TableNo == nil),
			cmp.Compare(deref0(a.TableNo), deref0(b.TableNo)))
	})
	m.plan.Tournaments = append(m.plan.Tournaments, *row)
}

func deref0(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// tournament checks q and derives its row without the teams and pairings;
// teams is each participant's name. problem says why q can't be imported.
func (m *mapper) tournament(sourceID string, q *TournamentCurrent) (row *TournamentRow, teams map[int]string, problem string) {
	info := q.Tournament
	if n := utf8.RuneCountInString(info.Name); n < 1 || n > 100 {
		return nil, nil, fmt.Sprintf("the name %q isn't 1 to 100 characters", info.Name)
	}
	teams = map[int]string{}
	found := map[string]int{}
	for _, s := range q.Standings {
		if _, ok := teams[s.ID]; ok {
			return nil, nil, fmt.Sprintf("participant %d is in the standings twice", s.ID)
		}
		if s.Seed < 1 {
			return nil, nil, fmt.Sprintf("%s has the seed %d", s.Name, s.Seed)
		}
		teams[s.ID] = s.Name
		t, err := m.findTeam(s.Name)
		if err != nil {
			return nil, nil, err.Error()
		}
		key := "name:" + foldName(s.Name)
		if t != nil {
			key = t.SourceID
		}
		if other, ok := found[key]; ok {
			return nil, nil, fmt.Sprintf("%s and %s are the same team", teams[other], s.Name)
		}
		found[key] = s.ID
	}
	rounds := slices.Clone(q.Rounds)
	slices.SortFunc(rounds, func(a, b TournamentRound) int { return cmp.Compare(a.Round, b.Round) })
	if len(rounds) == 0 || len(rounds) > maxRounds {
		return nil, nil, fmt.Sprintf("%d rounds", len(rounds))
	}
	lastPlayed := map[int]int{}
	for i, r := range rounds {
		if r.Round != i+1 {
			return nil, nil, "the rounds aren't numbered 1 to " + fmt.Sprint(len(rounds))
		}
		tables := map[int]bool{}
		for _, p := range r.Pairings {
			where := fmt.Sprintf("round %d pairing %d", r.Round, p.ID)
			if p.ResultStatus != "confirmed" {
				return nil, nil, fmt.Sprintf("%s is %s, not confirmed", where, p.ResultStatus)
			}
			sides := []int{p.AParticipantID}
			if p.BParticipantID != nil {
				sides = append(sides, *p.BParticipantID)
			}
			for _, id := range sides {
				if _, ok := teams[id]; !ok {
					return nil, nil, fmt.Sprintf("%s names participant %d, who isn't in the standings", where, id)
				}
				if lastPlayed[id] == r.Round {
					return nil, nil, fmt.Sprintf("%s: %s plays twice", where, teams[id])
				}
				lastPlayed[id] = r.Round
			}
			if p.BParticipantID == nil {
				if p.Table != nil {
					return nil, nil, where + " is a bye at a table"
				}
				continue
			}
			switch {
			case p.Table == nil || *p.Table < 1:
				return nil, nil, where + " has no table"
			case tables[*p.Table]:
				return nil, nil, fmt.Sprintf("%s: table %d twice", where, *p.Table)
			case p.AParticipantID == *p.BParticipantID:
				return nil, nil, where + " pairs a team with itself"
			case p.AGameWins < 0 || p.BGameWins < 0 || p.AGameWins+p.BGameWins > store.GamesPerMatch:
				return nil, nil, fmt.Sprintf("%s has the result %d:%d", where, p.AGameWins, p.BGameWins)
			}
			tables[*p.Table] = true
		}
	}
	start, finish, ok := m.tournamentDates(sourceID, q.Tournament)
	if !ok {
		return nil, nil, "no date: neither a single Quali-Turnier in the calendar nor a round timer"
	}
	slug := info.Slug
	if slug == "" {
		slug = TeamSlug(info.Name)
	}
	row = &TournamentRow{SourceID: sourceID, Slug: slug, Name: info.Name, Public: bool(info.PublicVisible),
		RoundsTotal: max(info.RoundsTotal, len(rounds)), StartsAt: *utcString(start), FinishedAt: *utcString(finish),
		Rounds: len(rounds)}
	if row.RoundsTotal > maxRounds {
		return nil, nil, fmt.Sprintf("%d rounds", row.RoundsTotal)
	}
	if season, ok := m.seasonOn(start.In(originalZone).Format(time.DateOnly)); ok {
		row.SeasonID = &season
	} else {
		m.warn("%s: no season had started by %s, imported without one", sourceID, start.In(originalZone).Format(time.DateOnly))
	}
	standings := slices.Clone(q.Standings)
	slices.SortFunc(standings, func(a, b TournamentStanding) int { return cmp.Or(cmp.Compare(a.Seed, b.Seed), cmp.Compare(a.ID, b.ID)) })
	for _, s := range standings {
		p := ParticipantRow{OriginalID: s.ID, Seed: s.Seed}
		if s.Dropped {
			after := lastPlayed[s.ID]
			p.DroppedAfter = &after
		}
		row.Participants = append(row.Participants, p)
	}
	return row, teams, ""
}

// tournamentDates is when the tournament started and finished. The original
// keeps neither: it started on the day of the calendar's Quali-Turnier event
// (the one nearest the last round's timer), else on the timer's day, at
// midnight since the calendar has no time; it finished when the last timer
// ran out.
func (m *mapper) tournamentDates(sourceID string, info *TournamentInfo) (start, finish time.Time, ok bool) {
	var timer time.Time
	if info.TimerEndsAt != nil {
		timer = time.UnixMilli(*info.TimerEndsAt).In(originalZone)
	}
	var days []time.Time
	for _, e := range m.snap.Calendar {
		title := foldName(e.Title)
		if !strings.Contains(title, "qualiturnier") && !strings.Contains(title, "qualifikationsturnier") {
			continue
		}
		if d, err := time.ParseInLocation(time.DateOnly, dateOnly(e.Date), originalZone); err == nil {
			days = append(days, d)
		}
	}
	slices.SortFunc(days, func(a, b time.Time) int { return a.Compare(b) })
	switch {
	case !timer.IsZero() && len(days) > 0:
		start = slices.MinFunc(days, func(a, b time.Time) int { return cmp.Compare(timer.Sub(a).Abs(), timer.Sub(b).Abs()) })
		if day := timer.Format(time.DateOnly); day != start.Format(time.DateOnly) {
			m.warn("%s: dated %s by the calendar, its last timer ran out on %s", sourceID, start.Format(time.DateOnly), day)
		}
	case len(days) == 1:
		start = days[0]
	case !timer.IsZero():
		start = time.Date(timer.Year(), timer.Month(), timer.Day(), 0, 0, 0, 0, originalZone)
	default:
		return start, finish, false
	}
	finish = start
	if timer.After(start) {
		finish = timer
	}
	return start, finish, true
}

// findTeam is the imported team called name, also under a name that differs
// only in case, accents or punctuation; nil if there is none.
func (m *mapper) findTeam(name string) (*TeamRow, error) {
	if t := m.teams[name]; t != nil {
		return t, nil
	}
	var found *TeamRow
	for _, k := range slices.Sorted(maps.Keys(m.teams)) {
		t := m.teams[k]
		if foldName(t.Name) != foldName(name) && t.Slug != TeamSlug(name) {
			continue
		}
		if found != nil {
			return nil, fmt.Errorf("%s could be %s or %s", name, found.Name, t.Name)
		}
		found = t
	}
	return found, nil
}

func (m *mapper) participantTeam(sourceID, name string) string {
	t, _ := m.findTeam(name)
	if t == nil {
		return m.team(name)
	}
	if t.Name != name {
		m.warn("%s names team %s, taken as %s", sourceID, name, t.Name)
	}
	return t.SourceID
}
