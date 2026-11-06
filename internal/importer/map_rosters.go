package importer

import (
	"maps"
	"slices"
	"strings"
)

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
