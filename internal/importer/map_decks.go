package importer

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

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
