package importer

import (
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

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

// maxTeamLink is Inkwell's own limit for a team's links.
const maxTeamLink = 300

// mapTeamLinks takes the links on the current season's team pages that are
// https URLs, as Inkwell requires of them, or handles (socialLink). Teams without a page keep the links
// they have here.
func (m *mapper) mapTeamLinks() {
	for _, slug := range slices.Sorted(maps.Keys(m.snap.TeamPages)) {
		page := m.snap.TeamPages[slug]
		if page.Socials == nil {
			continue
		}
		row := m.teams[page.Team.Name]
		if row == nil {
			m.warn("the team page %s names no imported team, its links skipped", slug)
			continue
		}
		row.HasLinks = true
		s := page.Socials
		for _, l := range []struct {
			name string
			from *string
			to   **string
		}{
			{"homepage", s.Homepage, &row.Homepage}, {"instagram", s.Instagram, &row.Instagram}, {"twitch", s.Twitch, &row.Twitch},
			{"youtube", s.YouTube, &row.YouTube}, {"twitter", s.Twitter, &row.TwitterX},
		} {
			if l.from == nil {
				continue
			}
			link, ok := socialLink(l.name, *l.from)
			switch {
			case ok:
			case l.name == "homepage":
				m.warn("%s %s %q not imported: not an https URL of at most %d characters", row.SourceID, l.name, *l.from, maxTeamLink)
			default:
				m.warn("%s %s %q not imported: neither a handle nor an https URL of at most %d characters", row.SourceID, l.name, *l.from, maxTeamLink)
			}
			*l.to = link
		}
	}
}

// teamLink is s trimmed, nil if that is empty; ok is false for anything but
// an https URL of at most maxTeamLink bytes.
func teamLink(s string) (link *string, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, true
	}
	u, err := url.Parse(s)
	if len(s) > maxTeamLink || err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return nil, false
	}
	return &s, true
}

type socialPlatform struct {
	handle *regexp.Regexp
	prefix string
	hosts  []string
}

// socialPlatforms' handles allow what the platforms allow.
var socialPlatforms = map[string]socialPlatform{
	"instagram": {regexp.MustCompile(`^[A-Za-z0-9._]{1,30}$`), "https://www.instagram.com/", []string{"instagram.com"}},
	"twitch":    {regexp.MustCompile(`^[A-Za-z0-9_]{1,25}$`), "https://www.twitch.tv/", []string{"twitch.tv"}},
	"youtube":   {regexp.MustCompile(`^[A-Za-z0-9._-]{3,30}$`), "https://www.youtube.com/@", []string{"youtube.com", "youtu.be"}},
	"twitter":   {regexp.MustCompile(`^[A-Za-z0-9_]{1,15}$`), "https://x.com/", []string{"x.com", "twitter.com"}},
}

var handleChar = regexp.MustCompile(`[A-Za-z0-9]`)

// socialLink is teamLink, except that on a known platform only a URL on the
// platform's own host counts, an http one becoming https, and a bare handle
// (with or without "@") becomes the platform's URL.
func socialLink(platform, s string) (*string, bool) {
	p, known := socialPlatforms[platform]
	if !known {
		return teamLink(s)
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, true
	}
	if h := strings.TrimPrefix(s, "@"); p.handle.MatchString(h) && handleChar.MatchString(h) {
		return teamLink(p.prefix + h)
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
		return nil, false
	}
	host := strings.ToLower(u.Hostname())
	host = strings.TrimPrefix(host, "www.")
	host = strings.TrimPrefix(host, "m.")
	if !slices.Contains(p.hosts, host) {
		return nil, false
	}
	if u.Scheme == "http" {
		u.Scheme, u.Host = "https", u.Hostname()
	}
	return teamLink(u.String())
}
