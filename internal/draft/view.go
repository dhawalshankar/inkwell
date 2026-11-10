package draft

import (
	"encoding/json"
	"time"

	"inkwell/internal/league"
)

type GatesJSON struct {
	Lists   *string `json:"lists"`
	Prep    *string `json:"prep"`
	Seeding *string `json:"seeding"`
	Start   *string `json:"start"`
}

type ViewerJSON struct {
	Role string   `json:"role"`
	Side *string  `json:"side"`
	Can  []string `json:"can"`
}

type TeamJSON struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type PlayerJSON struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type Slot struct {
	Slot   int         `json:"slot"`
	Deck   *int64      `json:"deck,omitempty"`
	Status string      `json:"status"`
	Reason *string     `json:"reason,omitempty"`
	Late   bool        `json:"late"`
	Player *PlayerJSON `json:"player,omitempty"`
	Ink    *string     `json:"ink,omitempty"`
	Inks   []string    `json:"inks,omitempty"`
	List   *string     `json:"list,omitempty"`
}

type RollJSON struct {
	A *int `json:"a,omitempty"`
	B *int `json:"b,omitempty"`
}

type RollsJSON struct {
	Rounds []RollJSON `json:"rounds"`
	Winner *string    `json:"winner"`
}

type PickSide struct {
	Picked bool   `json:"picked"`
	Deck   *int64 `json:"deck,omitempty"`
	Slot   *int   `json:"slot,omitempty"`
}

type RevealedJSON struct {
	A PickSide `json:"a"`
	B PickSide `json:"b"`
}

type PicksJSON struct {
	Round *string  `json:"round"`
	Table *int     `json:"table,omitempty"`
	A     PickSide `json:"a"`
	B     PickSide `json:"b"`
	// The start decks once revealed, for the teams, the judge and admins.
	Revealed *RevealedJSON `json:"revealed,omitempty"`
}

type TableSide struct {
	Player *PlayerJSON `json:"player,omitempty"`
	Ink    *string     `json:"ink,omitempty"`
	Inks   []string    `json:"inks,omitempty"`
	Deck   *int64      `json:"deck,omitempty"`
}

type GameJSON struct {
	No       int    `json:"no"`
	OnPlay   string `json:"onPlay"`
	Winner   string `json:"winner"`
	Overtime bool   `json:"overtime"`
	Awarded  bool   `json:"awarded"`
	// The rules allow voiding it: a table's last game, no later decider open.
	Voidable bool `json:"voidable"`
}

type TableJSON struct {
	No    int        `json:"no"`
	A     TableSide  `json:"a"`
	B     TableSide  `json:"b"`
	Games []GameJSON `json:"games"`
	Done  bool       `json:"done"`
	// Who is on the play in the next game to report; nil once done.
	NextOnPlay *string `json:"nextOnPlay"`
	// The rules allow table_end: one game, which went to overtime.
	CanEnd bool `json:"canEnd"`
}

type ScoreJSON struct {
	A int `json:"a"`
	B int `json:"b"`
}

type WarningJSON struct {
	Seq      int64   `json:"seq"`
	At       string  `json:"at"`
	Team     string  `json:"team"`
	Player   *string `json:"player"`
	Category string  `json:"category"`
}

type LogEntry struct {
	Seq  int64          `json:"seq"`
	Type string         `json:"type"`
	At   string         `json:"at"`
	Team *string        `json:"team"`
	Data map[string]any `json:"data"`
}

type View struct {
	MatchID   int64     `json:"matchId"`
	Seq       int64     `json:"seq"`
	ServerNow string    `json:"serverNow"`
	Phase     string    `json:"phase"`
	Gates     GatesJSON `json:"gates"`
	Opened    bool      `json:"opened"`
	Override  bool      `json:"override"`
	// An admin took the seated match off live; nothing can be reported.
	Stopped bool       `json:"stopped"`
	Viewer  ViewerJSON `json:"viewer"`
	Teams   struct {
		A TeamJSON `json:"a"`
		B TeamJSON `json:"b"`
	} `json:"teams"`
	Decks struct {
		A []Slot `json:"a"`
		B []Slot `json:"b"`
	} `json:"decks"`
	Roll     RollsJSON      `json:"roll"`
	Picks    PicksJSON      `json:"picks"`
	Tables   []TableJSON    `json:"tables"`
	Score    ScoreJSON      `json:"score"`
	Warnings *[]WarningJSON `json:"warnings,omitempty"`
	Log      []LogEntry     `json:"log"`
}

const deckSlots = 3

func rfc(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := t.UTC().Format(time.RFC3339)
	return &v
}

func ptr[T any](v T) *T { return &v }

func (v Viewer) staff() bool { return v.Role == RoleJudge || v.Role == RoleAdmin }

func (v Viewer) participant() bool { return v.staff() || v.Role == RoleTeam }

// sees says whether v may see side's hidden things (lists, picks, reasons).
func (v Viewer) sees(side string) bool { return v.staff() || (v.Role == RoleTeam && v.Side == side) }

// Project is s as v may see it at now: nothing hidden from v is in it.
func Project(r Room, s State, v Viewer, now time.Time) View {
	phase := s.phaseAt(now)
	out := View{MatchID: r.Match.ID, Seq: s.Seq, ServerNow: now.UTC().Format(time.RFC3339), Phase: phase,
		Opened: s.Opened, Override: s.Override, Tables: []TableJSON{}, Log: []LogEntry{}}
	g := s.Gates()
	out.Gates = GatesJSON{rfc(g.Lists), rfc(g.Prep), rfc(g.Seeding), rfc(g.Start)}
	out.Viewer = ViewerJSON{Role: v.Role, Can: s.Can(v, now)}
	if v.Role == RoleTeam {
		out.Viewer.Side = ptr(v.Side)
	}
	out.Teams.A = TeamJSON{r.TeamA.Slug, r.TeamA.Name}
	out.Teams.B = TeamJSON{r.TeamB.Slug, r.TeamB.Name}
	lists := s.passed(ListsBefore, now)
	prep := s.passed(PrepBefore, now)
	out.Decks.A = s.slots(SideA, v, lists, prep)
	out.Decks.B = s.slots(SideB, v, lists, prep)

	out.Roll.Rounds = []RollJSON{}
	for _, rr := range s.Rolls {
		out.Roll.Rounds = append(out.Roll.Rounds, RollJSON{rr.A, rr.B})
	}
	if s.RollWinner != "" {
		out.Roll.Winner = ptr(s.RollWinner)
	}

	if round := s.pickRound(phase); round != "" {
		out.Picks.Round = ptr(round)
		table := 0
		if round == RoundDecider {
			table = s.OpenDecider
			out.Picks.Table = ptr(table)
		}
		k := pickKey(round, table)
		for _, side := range []string{SideA, SideB} {
			p := PickSide{}
			if deck, ok := s.picks[k][side]; ok {
				p.Picked = true
				if v.sees(side) {
					p.Deck, p.Slot = ptr(deck), ptr(s.decks[deck].Slot)
				}
			}
			if side == SideA {
				out.Picks.A = p
			} else {
				out.Picks.B = p
			}
		}
	}

	if s.Start != nil && v.participant() {
		rev := &RevealedJSON{}
		for _, side := range []string{SideA, SideB} {
			deck := s.Start[side]
			p := PickSide{Picked: true, Slot: ptr(s.decks[deck].Slot)}
			if v.sees(side) {
				p.Deck = ptr(deck)
			}
			if side == SideA {
				rev.A = p
			} else {
				rev.B = p
			}
		}
		out.Picks.Revealed = rev
	}

	out.Stopped = s.stopped()
	// Results are public only while the match is published (an admin may
	// take it back mid-room).
	results := v.participant() || r.Match.Published
	for _, t := range s.Tables {
		if !results {
			break
		}
		tj := TableJSON{No: t.No, Games: []GameJSON{}, Done: t.Done(), CanEnd: t.canEnd(),
			A: s.tableSide(t.DeckA, v.sees(SideA)), B: s.tableSide(t.DeckB, v.sees(SideB))}
		for i, g := range t.Games {
			on := SideB
			if g.AOnPlay {
				on = SideA
			}
			tj.Games = append(tj.Games, GameJSON{g.No, on, g.Winner, g.Overtime, g.Awarded,
				i == len(t.Games)-1 && !s.laterDecider(t.No)})
		}
		if !tj.Done {
			on := SideB
			if t.aOnPlay(len(t.Games) + 1) {
				on = SideA
			}
			tj.NextOnPlay = &on
		}
		out.Tables = append(out.Tables, tj)
	}
	if results {
		out.Score.A, out.Score.B = s.Score()
	}

	if v.participant() {
		list := []WarningJSON{}
		for _, w := range s.Warnings {
			list = append(list, WarningJSON{w.Seq, w.At.UTC().Format(time.RFC3339), w.Team, w.PlayerName, w.CategoryName})
		}
		out.Warnings = &list
	}
	for _, e := range s.events {
		if entry, ok := s.logEntry(e, v, prep, results); ok {
			out.Log = append(out.Log, entry)
		}
	}
	return out
}

func (s State) slots(side string, v Viewer, lists, prep bool) []Slot {
	decks := s.sideDecks(side)
	out := []Slot{}
	for no := 1; no <= deckSlots; no++ {
		slot := Slot{Slot: no, Status: StatusMissing}
		for _, d := range decks {
			if d.Slot != no {
				continue
			}
			rev := s.review(d.ID)
			slot.Status, slot.Late = rev.Status, s.late(d)
			own := v.sees(side)
			if own {
				slot.Deck, slot.Reason = ptr(d.ID), rev.Reason
			}
			if own || (v.Role == RoleTeam && prep) {
				slot.Player = &PlayerJSON{d.PlayerSlug, d.Player}
				slot.Ink, slot.Inks = ptr(d.Inks), league.Inks(d.Inks)
			}
			if (v.Role == RoleTeam && v.Side == side) || (v.staff() && lists) {
				slot.List = ptr(d.List)
			}
		}
		out = append(out, slot)
	}
	for _, d := range decks {
		if d.Slot > deckSlots {
			out = append(out, Slot{Slot: d.Slot, Status: s.review(d.ID).Status, Late: s.late(d)})
		}
	}
	return out
}

func (s State) tableSide(deck int64, own bool) TableSide {
	d, ok := s.decks[deck]
	if !ok {
		return TableSide{}
	}
	ts := TableSide{Player: &PlayerJSON{d.PlayerSlug, d.Player}, Ink: ptr(d.Inks), Inks: league.Inks(d.Inks)}
	if own {
		ts.Deck = ptr(deck)
	}
	return ts
}

func payloadMap(e Event) map[string]any {
	m := map[string]any{}
	_ = json.Unmarshal(e.Payload, &m)
	return m
}

// logEntry is e as v may see it; ok is false for an event v doesn't see at all.
func (s State) logEntry(e Event, v Viewer, prep, results bool) (LogEntry, bool) {
	entry := LogEntry{Seq: e.Seq, Type: e.Type, At: e.At.UTC().Format(time.RFC3339), Data: map[string]any{}}
	if e.Team != nil {
		side := SideA
		if *e.Team == s.Match.TeamB {
			side = SideB
		}
		entry.Team = &side
	}
	full := payloadMap(e)
	keep := func(keys ...string) {
		for _, k := range keys {
			if val, ok := full[k]; ok {
				entry.Data[k] = val
			}
		}
	}
	side, _ := full["team"].(string)
	switch e.Type {
	case EvOpen, EvReset:
	case EvDeckApprove:
		keep("team", "slot")
		if v.sees(side) {
			keep("deck")
		}
	case EvDeckReject:
		keep("team", "slot")
		if v.sees(side) {
			keep("deck", "reason")
		}
	case EvDeckResubmit:
		keep("team", "slot", "late")
		if v.sees(side) {
			keep("deck", "inks")
		} else if v.Role == RoleTeam && prep {
			keep("inks")
		}
	case EvDeckOverride:
		if v.staff() {
			keep("note")
		}
	case EvGame, EvGameVoid, EvTableEnd, EvFinish, EvSeated, EvDeciderSeated:
		if !results {
			return entry, false
		}
		if e.Type == EvDeciderSeated {
			keep("table")
		} else if e.Type != EvSeated {
			entry.Data = full
		}
	case EvRoll, EvRollResult, EvDeciderOpen:
		entry.Data = full
	case EvPick:
		keep("round", "table", "team")
		if v.sees(side) {
			keep("deck")
		}
	case EvReveal:
		keep("round")
		if v.participant() {
			for _, k := range []string{SideA, SideB} {
				if sd, ok := full[k].(map[string]any); ok {
					entry.Data[k] = map[string]any{"slot": sd["slot"]}
				}
			}
		}
	case EvWarning:
		if !v.participant() {
			return entry, false
		}
		keep("team", "playerName", "categoryName")
	default:
		return entry, false
	}
	return entry, true
}
