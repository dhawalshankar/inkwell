package importer

import (
	"maps"
	"slices"
	"strings"
)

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
