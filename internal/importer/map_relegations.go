package importer

import (
	"fmt"
	"maps"
	"slices"
	"time"
)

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
