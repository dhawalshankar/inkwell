package importer

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

var streamChannels = map[string]bool{"ltd1": true, "ltd2": true, "own": true}

func trimmed(s *string) *string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	v := strings.TrimSpace(*s)
	return &v
}

// mapStreamers returns the streamers' source_ids by lowercased name.
func (m *mapper) mapStreamers() map[string]string {
	byName := map[string]string{}
	if slices.Contains(m.snap.NotFound, streamersPath) {
		m.warn("%s is not in the source: no streamers imported", streamersPath)
		return byName
	}
	slugs := map[string]string{}
	for _, s := range slices.SortedFunc(slices.Values(m.snap.Streamers), func(a, b Streamer) int { return a.ID - b.ID }) {
		sourceID := fmt.Sprintf("streamer:%d", s.ID)
		name := strings.TrimSpace(s.Name)
		if name == "" {
			m.warn("%s has no name, skipped", sourceID)
			continue
		}
		slug := strings.TrimSpace(s.Slug)
		if slug == "" {
			slug = TeamSlug(name)
		}
		if prev, ok := slugs[slug]; ok {
			m.warn("%s has the slug %s of %s, skipped", sourceID, slug, prev)
			continue
		}
		key := strings.ToLower(name)
		if prev, ok := byName[key]; ok {
			m.warn("%s has the name %s of %s, skipped", sourceID, name, prev)
			continue
		}
		slugs[slug], byName[key] = sourceID, sourceID
		m.plan.Streamers = append(m.plan.Streamers, StreamerRow{SourceID: sourceID, Slug: slug, Name: name,
			Bio: trimmed(s.Bio), Twitch: trimmed(s.Twitch), YouTube: trimmed(s.YouTube), Instagram: trimmed(s.Instagram),
			TwitterX: trimmed(s.TwitterX), Facebook: trimmed(s.Facebook), StreamURL: trimmed(s.StreamURL)})
		if photo := trimmed(s.PhotoURL); photo != nil {
			m.plan.Files = append(m.plan.Files, FileRow{Kind: FileStreamerPhoto, OwnerSourceID: sourceID, URL: *photo})
		}
	}
	return byName
}

func (m *mapper) mapStreams(streamers map[string]string) {
	if slices.Contains(m.snap.NotFound, streamsPath) {
		m.warn("%s is not in the source: no streams imported", streamsPath)
		return
	}
	var unmatched, unknown []string
	streamOf := map[string]string{}
	for _, s := range slices.SortedFunc(slices.Values(m.snap.Streams), func(a, b Stream) int { return a.ID - b.ID }) {
		sourceID := fmt.Sprintf("stream:%d", s.ID)
		match, ok := m.streamMatch(sourceID, s)
		if !ok {
			teams := ", no teams"
			if s.TeamAName != "" || s.TeamBName != "" {
				teams = fmt.Sprintf(" %s – %s", s.TeamAName, s.TeamBName)
			}
			unmatched = append(unmatched, fmt.Sprintf("%s (%s%s)", sourceID, s.StreamDate, teams))
			continue
		}
		streamer, ok := streamers[strings.ToLower(strings.TrimSpace(s.MainStreamer))]
		if !ok {
			name := s.MainStreamer
			if strings.TrimSpace(name) == "" {
				name = "no streamer"
			}
			unknown = append(unknown, fmt.Sprintf("%s (%s)", sourceID, name))
			continue
		}
		if prev, ok := streamOf[match]; ok {
			m.warn("%s and %s are both streams of %s; %s skipped", prev, sourceID, match, sourceID)
			continue
		}
		streamOf[match] = sourceID
		channel := trimmed(s.ChannelType)
		if channel != nil && !streamChannels[*channel] {
			m.warn("%s has the unknown channel %q, imported without one", sourceID, *channel)
			channel = nil
		}
		m.plan.Streams = append(m.plan.Streams, StreamRow{SourceID: sourceID, MatchSourceID: match, StreamerSourceID: streamer,
			CoStreamer: trimmed(s.CoStreamer), Channel: channel, StreamURL: trimmed(s.StreamURL), VodURL: trimmed(s.VodURL)})
	}
	if len(unknown) > 0 {
		m.warn("%d streams name a streamer not in %s, skipped: %s", len(unknown), streamersPath, strings.Join(unknown, ", "))
	}
	if len(unmatched) > 0 {
		m.warn("%d streams match no imported match, skipped: %s", len(unmatched), strings.Join(unmatched, ", "))
	}
}

// streamMatch finds the match of the season the stream's date falls in that
// is on that day in Berlin between the stream's teams, either way round.
func (m *mapper) streamMatch(sourceID string, s Stream) (string, bool) {
	if s.TeamAName == "" || s.TeamBName == "" {
		return "", false
	}
	season, ok := m.seasonOn(s.StreamDate)
	if !ok {
		return "", false
	}
	var found []string
	for _, row := range m.plan.Matches {
		if row.SeasonID != season || row.ScheduledAt == nil {
			continue
		}
		t, err := time.Parse(time.RFC3339, *row.ScheduledAt)
		if err != nil || t.In(originalZone).Format(time.DateOnly) != s.StreamDate {
			continue
		}
		a, b := row.TeamASourceID, row.TeamBSourceID
		if m.isTeam(s.TeamAName, a) && m.isTeam(s.TeamBName, b) || m.isTeam(s.TeamAName, b) && m.isTeam(s.TeamBName, a) {
			found = append(found, row.SourceID)
		}
	}
	if len(found) > 1 {
		m.warn("%s could be any of %s", sourceID, strings.Join(found, ", "))
	}
	if len(found) != 1 {
		return "", false
	}
	return found[0], true
}

// seasonOn is the season that started last on or before date (by its first
// matchday), so its playoffs and relegation count to it.
func (m *mapper) seasonOn(date string) (int64, bool) {
	var season int64
	start := ""
	for _, s := range m.plan.Seasons {
		if s.StartsOn != nil && *s.StartsOn <= date && *s.StartsOn > start {
			season, start = s.ID, *s.StartsOn
		}
	}
	return season, start != ""
}

// isTeam says whether name is the team with sourceID, also under an old name
// whose slug is the team's logo slug (as deckTeam).
func (m *mapper) isTeam(name, sourceID string) bool {
	t := m.teamBySource[sourceID]
	if t == nil {
		return false
	}
	slug := TeamSlug(name)
	return foldName(t.Name) == foldName(name) || t.Slug == slug || m.logoByName[t.Name] == slug
}
