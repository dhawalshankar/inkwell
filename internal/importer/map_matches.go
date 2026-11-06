package importer

import (
	"fmt"
	"inkwell/internal/league"
	"slices"
	"strings"
)

var stageByLabel = map[string]string{
	"Halbfinale 1": "semi1", "Halbfinale 2": "semi2", "Finale": "final", "Spiel um Platz 3": "third",
}

var knownInks = map[string]bool{"amber": true, "amethyst": true, "emerald": true, "ruby": true, "sapphire": true, "steel": true}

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
