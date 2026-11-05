package importer

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// AliasSuggestion is a guess that Alias and Canonical are one player. It is
// never applied by itself.
type AliasSuggestion struct {
	Alias     string
	Canonical string
	Reason    string
}

type sighting struct {
	season int
	team   string
	slug   string
	name   string
	roster bool
	photo  *string
}

// DetectAliases suggests player slugs that probably name one person: a slug
// that gained or lost the team's tag between seasons, the same name under
// another slug on the same team in another season, and a lineup slug that isn't
// on the season's roster while the team's roster has the name, or the slug
// after some other tag (a player who changed teams); and two slugs with the
// same photo. Slugs are read through
// aliases, so known merges aren't suggested again.
func DetectAliases(snap *Snapshot, aliases map[string]string) []AliasSuggestion {
	canonical := func(slug string) string {
		if c, ok := aliases[slug]; ok {
			return c
		}
		return slug
	}
	demo := map[string]bool{}
	shortByTeam := map[string]string{}
	for _, t := range snap.Teams {
		if string(t.Division) == demoDivision {
			demo[t.Name] = true
		}
		if t.Short != nil {
			shortByTeam[t.Name] = foldName(*t.Short)
		}
	}

	var seen []sighting
	for _, s := range snap.Seasons {
		if elo := snap.Elo[s]; elo != nil {
			for _, div := range elo.Divisions {
				for _, p := range div.Players {
					if p.Slug != "" && !demo[p.TeamName] {
						seen = append(seen, sighting{s, p.TeamName, canonical(p.Slug), p.Name, true, p.ImageURL})
					}
				}
			}
		}
	}
	type seasonMatch struct {
		season int
		detail *MatchDetail
	}
	var played []seasonMatch
	for _, l := range snap.Matches {
		played = append(played, seasonMatch{l.Season, snap.MatchDetails[l.ID]})
	}
	relegations, _ := joinRelegations(snap)
	for _, r := range relegations {
		played = append(played, seasonMatch{r.season, r.detail})
	}
	for _, pm := range played {
		d := pm.detail
		if d == nil || d.Mode == "preview" {
			continue
		}
		for _, t := range d.Tables {
			for i, side := range []TableSide{t.A, t.B} {
				team := d.TeamA.Name
				if i == 1 {
					team = d.TeamB.Name
				}
				if side.PlayerSlug != nil && *side.PlayerSlug != "" && !demo[team] {
					seen = append(seen, sighting{pm.season, team, canonical(*side.PlayerSlug), side.Player, false, side.ImageURL})
				}
			}
		}
	}

	latest := map[string]int{}
	onRoster := map[[2]string]bool{}
	type teamSlug struct{ team, slug string }
	seasonsOf := map[teamSlug]map[int]bool{}
	for _, e := range seen {
		latest[e.slug] = max(latest[e.slug], e.season)
		if e.roster {
			onRoster[[2]string{fmt.Sprint(e.season), e.slug}] = true
		}
		k := teamSlug{e.team, e.slug}
		if seasonsOf[k] == nil {
			seasonsOf[k] = map[int]bool{}
		}
		seasonsOf[k][e.season] = true
	}

	found := map[[2]string]AliasSuggestion{}
	suggest := func(alias, canon, reason string) {
		if alias == canon {
			return
		}
		if _, ok := aliases[alias]; ok {
			return
		}
		key := [2]string{alias, canon}
		if _, ok := found[key]; !ok {
			found[key] = AliasSuggestion{alias, canon, reason}
		}
	}
	// newer orders two slugs by the latest season they appear in; on a tie it
	// keeps the preferred one as canonical.
	newer := func(preferred, other string) (alias, canon string) {
		if latest[other] > latest[preferred] {
			return preferred, other
		}
		return other, preferred
	}

	slugsByTeam := map[string][]string{}
	for k := range seasonsOf {
		slugsByTeam[k.team] = append(slugsByTeam[k.team], k.slug)
	}
	for _, team := range slices.Sorted(maps.Keys(slugsByTeam)) {
		slugs := slices.Sorted(slices.Values(slugsByTeam[team]))
		for _, short := range slugs {
			for _, long := range slugs {
				tag, rest, ok := strings.Cut(long, "-")
				if !ok || rest != short || !isTeamTag(tag, team, shortByTeam[team]) {
					continue
				}
				if maps.Equal(seasonsOf[teamSlug{team, short}], seasonsOf[teamSlug{team, long}]) {
					continue
				}
				alias, canon := newer(long, short)
				suggest(alias, canon, fmt.Sprintf("%s and %s on %s, with and without the team tag %q", short, long, team, tag))
			}
		}
	}

	type teamName struct{ team, name string }
	byName := map[teamName]map[string]bool{}
	for _, e := range seen {
		k := teamName{e.team, foldName(e.name)}
		if k.name == "" {
			continue
		}
		if byName[k] == nil {
			byName[k] = map[string]bool{}
		}
		byName[k][e.slug] = true
	}
	for _, k := range slices.SortedFunc(maps.Keys(byName), func(a, b teamName) int {
		return cmp.Or(cmp.Compare(a.team, b.team), cmp.Compare(a.name, b.name))
	}) {
		slugs := slices.Sorted(maps.Keys(byName[k]))
		for i, a := range slugs {
			for _, b := range slugs[i+1:] {
				if latest[a] == latest[b] {
					continue
				}
				alias, canon := newer(a, b)
				suggest(alias, canon, fmt.Sprintf("%s and %s have the same name on %s in different seasons", alias, canon, k.team))
			}
		}
	}

	for _, e := range seen {
		if e.roster || onRoster[[2]string{fmt.Sprint(e.season), e.slug}] {
			continue
		}
		for _, r := range seen {
			if !r.roster || r.season != e.season || r.team != e.team || r.slug == e.slug {
				continue
			}
			alias, canon := newer(r.slug, e.slug)
			switch {
			case foldName(r.name) == foldName(e.name):
				suggest(alias, canon, fmt.Sprintf("%s plays for %s in season %d under the name of %s on its roster", e.slug, e.team, e.season, r.slug))
			case strings.HasSuffix(e.slug, "-"+r.slug):
				suggest(alias, canon, fmt.Sprintf("%s plays for %s in season %d, where %s is on the roster", e.slug, e.team, e.season, r.slug))
			}
		}
	}

	photoOf := map[string]map[string]bool{}
	addPhoto := func(slug string, url *string) {
		if slug == "" || url == nil || *url == "" {
			return
		}
		if photoOf[*url] == nil {
			photoOf[*url] = map[string]bool{}
		}
		photoOf[*url][canonical(slug)] = true
	}
	for _, e := range seen {
		addPhoto(e.slug, e.photo)
	}
	for _, p := range snap.PlayerIndex {
		addPhoto(p.Slug, p.ImageURL)
	}
	for slug, page := range snap.PlayerPages {
		addPhoto(slug, page.Player.ImageURL)
	}
	namesOf, teamsOf := map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, e := range seen {
		if namesOf[e.slug] == nil {
			namesOf[e.slug], teamsOf[e.slug] = map[string]bool{}, map[string]bool{}
		}
		namesOf[e.slug][foldName(e.name)] = true
		teamsOf[e.slug][e.team] = true
	}
	shareAny := func(a, b map[string]bool) bool {
		for k := range a {
			if b[k] {
				return true
			}
		}
		return false
	}
	tagged := func(a, b string) bool { return strings.HasSuffix(a, "-"+b) || strings.HasSuffix(b, "-"+a) }
	// A photo shared more widely is likely a placeholder, and two strangers with
	// one photo are likely a mix-up on the original.
	for _, url := range slices.Sorted(maps.Keys(photoOf)) {
		slugs := slices.Sorted(maps.Keys(photoOf[url]))
		if len(slugs) != 2 {
			continue
		}
		if a, b := slugs[0], slugs[1]; !shareAny(namesOf[a], namesOf[b]) && !shareAny(teamsOf[a], teamsOf[b]) && !tagged(a, b) {
			continue
		}
		canon := slugs[0]
		for _, s := range slugs[1:] {
			rosteredLast := func(slug string) bool { return onRoster[[2]string{fmt.Sprint(latest[slug]), slug}] }
			if latest[s] > latest[canon] || latest[s] == latest[canon] && rosteredLast(s) && !rosteredLast(canon) {
				canon = s
			}
		}
		for _, s := range slugs {
			suggest(s, canon, fmt.Sprintf("%s and %s: same photo only, check", s, canon))
		}
	}

	out := slices.Collect(maps.Values(found))
	slices.SortFunc(out, func(a, b AliasSuggestion) int {
		return cmp.Or(cmp.Compare(a.Alias, b.Alias), cmp.Compare(a.Canonical, b.Canonical))
	})
	return out
}

// isTeamTag accepts the team's short name or the start of a word of its name,
// so "owl" tags Amber Owls as well as "ao" does.
func isTeamTag(tag, team, short string) bool {
	if tag == "" {
		return false
	}
	if tag == short {
		return true
	}
	for _, word := range strings.Split(TeamSlug(team), "-") {
		if len(tag) >= 3 && strings.HasPrefix(word, tag) {
			return true
		}
	}
	return false
}
