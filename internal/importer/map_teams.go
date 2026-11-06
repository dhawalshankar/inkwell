package importer

import "fmt"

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
