package draft

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxText = 500

var Roll = func() int {
	n, err := rand.Int(rand.Reader, big.NewInt(20))
	if err != nil {
		panic(err)
	}
	return int(n.Int64()) + 1
}

type deckP struct {
	Deck   int64  `json:"deck"`
	Team   string `json:"team"`
	Slot   int    `json:"slot"`
	Reason string `json:"reason,omitempty"`
	Inks   string `json:"inks,omitempty"`
	Late   bool   `json:"late,omitempty"`
}

type overrideP struct {
	Note string `json:"note"`
}

type rollP struct {
	Team  string `json:"team"`
	Round int    `json:"round"`
	Value int    `json:"value"`
}

type rollResultP struct {
	Round  int     `json:"round"`
	A      int     `json:"a"`
	B      int     `json:"b"`
	Winner *string `json:"winner"`
}

type pickP struct {
	Round string `json:"round"`
	Table int    `json:"table,omitempty"`
	Deck  int64  `json:"deck"`
	Team  string `json:"team"`
}

type revealSide struct {
	Deck int64 `json:"deck"`
	Slot int   `json:"slot"`
}

type revealP struct {
	Round string     `json:"round"`
	A     revealSide `json:"a"`
	B     revealSide `json:"b"`
}

type seatP struct {
	No        int    `json:"no"`
	DeckA     int64  `json:"deckA"`
	DeckB     int64  `json:"deckB"`
	PlayerA   int64  `json:"playerA"`
	PlayerB   int64  `json:"playerB"`
	InkA      string `json:"inkA"`
	InkB      string `json:"inkB"`
	AOnPlayG1 bool   `json:"aOnPlayG1"`
}

type seatedP struct {
	Tables []seatP `json:"tables"`
}

type gameP struct {
	Table    int    `json:"table"`
	Game     int    `json:"game"`
	Winner   string `json:"winner"`
	Overtime bool   `json:"overtime"`
}

type voidP struct {
	Table int `json:"table"`
	Game  int `json:"game"`
}

type tableP struct {
	Table int `json:"table"`
}

type deciderSeatedP struct {
	Table   int    `json:"table"`
	DeckA   int64  `json:"deckA"`
	DeckB   int64  `json:"deckB"`
	PlayerA int64  `json:"playerA"`
	PlayerB int64  `json:"playerB"`
	InkA    string `json:"inkA"`
	InkB    string `json:"inkB"`
	AOnPlay bool   `json:"aOnPlay"`
}

type warningP struct {
	Warning      int64   `json:"warning"`
	Team         string  `json:"team"`
	Player       *int64  `json:"player,omitempty"`
	PlayerName   *string `json:"playerName,omitempty"`
	Category     int64   `json:"category"`
	CategoryName string  `json:"categoryName"`
}

type finishP struct {
	ScoreA int `json:"scoreA"`
	ScoreB int `json:"scoreB"`
	// The side the last decider's game was awarded to, when the knockout
	// was still level after MaxTables.
	Award string `json:"award,omitempty"`
}

const (
	StatusMissing  = "missing"
	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusRejected = "rejected"
)

// Review is the judge's verdict on one deck, as the room events give it.
type Review struct {
	Status string
	Reason *string
	By     *int64
	At     time.Time
}

type Game struct {
	No       int
	Winner   string
	Overtime bool
	Awarded  bool
	AOnPlay  bool
	By       *int64
	At       time.Time
}

type Table struct {
	No               int
	DeckA, DeckB     int64
	PlayerA, PlayerB int64
	InkA, InkB       string
	// For a decider: A's side in its one game.
	AOnPlayG1 bool
	Games     []Game
	Ended     bool
}

// Done: two games, one after an overtime game 1 and table_end, or a decider's one.
func (t Table) Done() bool {
	if t.No > 3 {
		return len(t.Games) >= 1
	}
	return len(t.Games) >= 2 || (t.Ended && len(t.Games) == 1)
}

func (t Table) canEnd() bool {
	return t.No <= 3 && len(t.Games) == 1 && t.Games[0].No == 1 && t.Games[0].Overtime && !t.Ended
}

func (t Table) aOnPlay(game int) bool {
	if t.No > 3 || game == 1 {
		return t.AOnPlayG1
	}
	return !t.AOnPlayG1
}

func (t Table) game(no int) *Game {
	for i := range t.Games {
		if t.Games[i].No == no {
			return &t.Games[i]
		}
	}
	return nil
}

type RollRound struct {
	A, B *int
	Done bool
}

type Warning struct {
	Seq          int64
	At           time.Time
	ID           int64
	Team         string
	PlayerName   *string
	CategoryName string
}

type State struct {
	Match    Match
	Phase    string
	Seq      int64
	Opened   bool
	Override bool
	Finished bool
	Rolls    []RollRound
	// "a", "b" or "" before a round had a winner.
	RollWinner string
	// The revealed start decks by side; nil before the reveal.
	Start       map[string]int64
	Tables      []Table
	OpenDecider int
	Warnings    []Warning

	room    Room
	now     time.Time
	decks   map[int64]Deck
	sides   map[int64]string
	reviews map[int64]Review
	picks   map[string]map[string]int64
	events  []Event
}

func pickKey(round string, table int) string {
	if round == RoundDecider {
		return round + ":" + strconv.Itoa(table)
	}
	return round
}

// Replay folds the room's events after its last reset into a State at now.
func Replay(r Room, now time.Time) (State, error) {
	if r.Match.Format != "" {
		return State{Match: r.Match}, ErrFormat
	}
	s := State{Match: r.Match, room: r, now: now, decks: map[int64]Deck{}, sides: map[int64]string{},
		reviews: map[int64]Review{}, picks: map[string]map[string]int64{}}
	for _, d := range r.Decks {
		s.decks[d.ID] = d
		if d.TeamID == r.Match.TeamA {
			s.sides[d.ID] = SideA
		} else {
			s.sides[d.ID] = SideB
		}
	}
	start := 0
	for i, e := range r.Events {
		if e.Seq > s.Seq {
			s.Seq = e.Seq
		}
		if e.Type == EvReset {
			start = i + 1
		}
	}
	s.events = r.Events[start:]
	for _, e := range s.events {
		if err := s.apply(e); err != nil {
			return s, fmt.Errorf("room %d, event %d (%s): %w", r.Match.ID, e.Seq, e.Type, err)
		}
	}
	s.Phase = s.phaseAt(now)
	return s, nil
}

func decode(e Event, v any) error {
	if err := json.Unmarshal(e.Payload, v); err != nil {
		return fmt.Errorf("%w: %v", ErrPayload, err)
	}
	return nil
}

func (s *State) tableIndex(no int) int {
	return slices.IndexFunc(s.Tables, func(t Table) bool { return t.No == no })
}

func (s *State) apply(e Event) error {
	switch e.Type {
	case EvOpen:
		s.Opened = true
	case EvDeckApprove, EvDeckReject, EvDeckResubmit:
		var p deckP
		if err := decode(e, &p); err != nil {
			return err
		}
		switch e.Type {
		case EvDeckApprove:
			s.reviews[p.Deck] = Review{Status: StatusApproved, By: e.Account, At: e.At}
		case EvDeckReject:
			reason := p.Reason
			s.reviews[p.Deck] = Review{Status: StatusRejected, Reason: &reason, By: e.Account, At: e.At}
		default:
			delete(s.reviews, p.Deck)
		}
	case EvDeckOverride:
		s.Override = true
	case EvRoll:
		var p rollP
		if err := decode(e, &p); err != nil {
			return err
		}
		if p.Round < 1 || p.Round > len(s.Rolls)+1 {
			return ErrPayload
		}
		if p.Round > len(s.Rolls) {
			s.Rolls = append(s.Rolls, RollRound{})
		}
		v := p.Value
		if p.Team == SideA {
			s.Rolls[p.Round-1].A = &v
		} else {
			s.Rolls[p.Round-1].B = &v
		}
	case EvRollResult:
		var p rollResultP
		if err := decode(e, &p); err != nil {
			return err
		}
		if p.Round < 1 || p.Round > len(s.Rolls) {
			return ErrPayload
		}
		s.Rolls[p.Round-1].Done = true
		if p.Winner != nil {
			s.RollWinner = *p.Winner
		}
	case EvPick:
		var p pickP
		if err := decode(e, &p); err != nil {
			return err
		}
		k := pickKey(p.Round, p.Table)
		if s.picks[k] == nil {
			s.picks[k] = map[string]int64{}
		}
		s.picks[k][p.Team] = p.Deck
	case EvReveal:
		var p revealP
		if err := decode(e, &p); err != nil {
			return err
		}
		s.Start = map[string]int64{SideA: p.A.Deck, SideB: p.B.Deck}
	case EvSeated:
		var p seatedP
		if err := decode(e, &p); err != nil {
			return err
		}
		s.Tables = nil
		for _, t := range p.Tables {
			s.Tables = append(s.Tables, Table{No: t.No, DeckA: t.DeckA, DeckB: t.DeckB, PlayerA: t.PlayerA, PlayerB: t.PlayerB,
				InkA: t.InkA, InkB: t.InkB, AOnPlayG1: t.AOnPlayG1})
		}
	case EvGame:
		var p gameP
		if err := decode(e, &p); err != nil {
			return err
		}
		i := s.tableIndex(p.Table)
		if i < 0 {
			return ErrTable
		}
		t := &s.Tables[i]
		g := Game{No: p.Game, Winner: p.Winner, Overtime: p.Overtime, AOnPlay: t.aOnPlay(p.Game), By: e.Account, At: e.At}
		if old := t.game(p.Game); old != nil {
			*old = g
			if p.Game == 1 && !p.Overtime {
				t.Ended = false
			}
		} else {
			t.Games = append(t.Games, g)
			slices.SortFunc(t.Games, func(x, y Game) int { return x.No - y.No })
		}
	case EvGameVoid:
		var p voidP
		if err := decode(e, &p); err != nil {
			return err
		}
		i := s.tableIndex(p.Table)
		if i < 0 {
			return ErrTable
		}
		t := &s.Tables[i]
		t.Games = slices.DeleteFunc(t.Games, func(g Game) bool { return g.No == p.Game })
		t.Ended = false
	case EvTableEnd:
		var p tableP
		if err := decode(e, &p); err != nil {
			return err
		}
		i := s.tableIndex(p.Table)
		if i < 0 {
			return ErrTable
		}
		s.Tables[i].Ended = true
	case EvDeciderOpen:
		var p tableP
		if err := decode(e, &p); err != nil {
			return err
		}
		s.OpenDecider = p.Table
	case EvDeciderSeated:
		var p deciderSeatedP
		if err := decode(e, &p); err != nil {
			return err
		}
		s.Tables = append(s.Tables, Table{No: p.Table, DeckA: p.DeckA, DeckB: p.DeckB, PlayerA: p.PlayerA, PlayerB: p.PlayerB,
			InkA: p.InkA, InkB: p.InkB, AOnPlayG1: p.AOnPlay})
		s.OpenDecider = 0
	case EvWarning:
		var p warningP
		if err := decode(e, &p); err != nil {
			return err
		}
		s.Warnings = append(s.Warnings, Warning{Seq: e.Seq, At: e.At, ID: p.Warning, Team: p.Team, PlayerName: p.PlayerName,
			CategoryName: p.CategoryName})
	case EvFinish:
		var p finishP
		if err := decode(e, &p); err != nil {
			return err
		}
		if p.Award != "" {
			i := s.tableIndex(s.lastTable())
			if i < 0 || len(s.Tables[i].Games) == 0 {
				return ErrPayload
			}
			g := &s.Tables[i].Games[len(s.Tables[i].Games)-1]
			g.Winner, g.Awarded = p.Award, true
		}
		s.Finished = true
	case EvReset:
	default:
		return ErrUnknownEvent
	}
	return nil
}

func (s State) start() *time.Time { return s.Match.ScheduledAt }

func (s State) passed(before time.Duration, now time.Time) bool {
	if s.Opened {
		return true
	}
	start := s.start()
	return start != nil && !now.Before(start.Add(-before))
}

func (s State) sideDecks(side string) []Deck {
	var out []Deck
	for _, d := range s.room.Decks {
		if s.sides[d.ID] == side {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(x, y Deck) int { return x.Slot - y.Slot })
	return out
}

func (s State) review(deck int64) Review {
	if r, ok := s.reviews[deck]; ok {
		return r
	}
	return Review{Status: StatusPending}
}

func (s State) Review(deck int64) Review { return s.review(deck) }

func (s State) threeDecks() bool {
	return len(s.sideDecks(SideA)) >= 3 && len(s.sideDecks(SideB)) >= 3
}

func (s State) allApproved() bool {
	if !s.threeDecks() {
		return false
	}
	for _, d := range s.room.Decks {
		if s.review(d.ID).Status != StatusApproved {
			return false
		}
	}
	return true
}

func (s State) allDone() bool {
	if len(s.Tables) == 0 {
		return false
	}
	for _, t := range s.Tables {
		if !t.Done() {
			return false
		}
	}
	return true
}

// Score is games won over all tables.
func (s State) Score() (a, b int) {
	for _, t := range s.Tables {
		for _, g := range t.Games {
			switch g.Winner {
			case SideA:
				a++
			case SideB:
				b++
			}
		}
	}
	return a, b
}

func (s State) lastTable() int {
	no := 0
	for _, t := range s.Tables {
		no = max(no, t.No)
	}
	return no
}

func (s State) phaseAt(now time.Time) string {
	switch {
	case s.Finished || s.Match.HasResult:
		return PhaseFinished
	case len(s.Tables) > 0:
		switch {
		case s.OpenDecider > 0:
			return PhaseDeciderPick
		case s.allDone():
			return PhaseReview
		}
		return PhasePlaying
	case s.Start != nil:
		return PhasePickCounter
	case s.RollWinner != "":
		return PhasePickStart
	case !s.passed(ListsBefore, now):
		return PhaseWaiting
	case s.passed(SeedingBefore, now) && (s.Override || s.allApproved()):
		return PhaseRoll
	case s.passed(PrepBefore, now):
		return PhasePreparation
	}
	return PhaseCheck
}

// stuck: a knockout still level after its last possible decider, which
// only an awarded game ends.
func (s State) stuck() bool {
	a, b := s.Score()
	return s.Match.Knockout() && a == b && s.allDone() && s.lastTable() >= MaxTables
}

// stopped: an admin took the seated match off live (/admin/ergebnisse).
func (s State) stopped() bool {
	return len(s.Tables) > 0 && !s.Match.IsLive && !s.Match.HasResult && !s.Finished
}

func (s State) currentRound() int {
	if n := len(s.Rolls); n > 0 && !s.Rolls[n-1].Done {
		return n
	}
	return len(s.Rolls) + 1
}

func (s State) rolled(side string) bool {
	round := s.currentRound()
	if round > len(s.Rolls) {
		return false
	}
	r := s.Rolls[round-1]
	if side == SideA {
		return r.A != nil
	}
	return r.B != nil
}

func (s State) laterDecider(no int) bool {
	return s.OpenDecider > no || slices.ContainsFunc(s.Tables, func(t Table) bool { return t.No > 3 && t.No > no })
}

func (s State) pickRound(phase string) string {
	switch phase {
	case PhasePickStart:
		return RoundStart
	case PhasePickCounter:
		return RoundCounter
	case PhaseDeciderPick:
		return RoundDecider
	}
	return ""
}

func (s State) allowed(act string, v Viewer, now time.Time) error {
	phase := s.phaseAt(now)
	staff := v.Role == RoleJudge || v.Role == RoleAdmin
	team := v.Role == RoleTeam || v.Role == RoleAdmin
	in := func(phases ...string) bool { return slices.Contains(phases, phase) }
	reviewing := in(PhaseCheck, PhasePreparation) || (phase == PhaseRoll && len(s.Rolls) == 0)
	switch act {
	case ActOpen:
		switch {
		case !staff:
			return ErrForbidden
		case s.Opened:
			return ErrOpened
		case !in(PhaseWaiting, PhaseCheck, PhasePreparation):
			return ErrPhase
		}
	case ActApprove, ActReject:
		switch {
		case !staff:
			return ErrForbidden
		case !reviewing:
			return ErrPhase
		}
	case ActOverride:
		switch {
		case !staff:
			return ErrForbidden
		case s.Override:
			return ErrOverridden
		case !reviewing:
			return ErrPhase
		case !s.threeDecks():
			return ErrOverride
		}
	case ActRoll:
		switch {
		case !team:
			return ErrForbidden
		case phase != PhaseRoll:
			return ErrPhase
		case v.Role == RoleTeam && s.rolled(v.Side):
			return ErrRolled
		}
	case ActPick:
		switch {
		case !team:
			return ErrForbidden
		case s.pickRound(phase) == "":
			return ErrPhase
		case s.stopped():
			return ErrStopped
		}
	case ActGame:
		switch {
		case !team && !staff:
			return ErrForbidden
		case phase != PhasePlaying && !(staff && phase == PhaseReview):
			return ErrPhase
		case s.stopped():
			return ErrStopped
		}
	case ActVoid:
		switch {
		case !staff:
			return ErrForbidden
		case !in(PhasePlaying, PhaseReview):
			return ErrPhase
		case s.stopped():
			return ErrStopped
		}
	case ActTableEnd:
		switch {
		case !team && !staff:
			return ErrForbidden
		case phase != PhasePlaying:
			return ErrPhase
		case s.stopped():
			return ErrStopped
		}
	case ActFinish, ActAward:
		switch {
		case !staff:
			return ErrForbidden
		case phase != PhaseReview:
			return ErrPhase
		case s.stopped():
			return ErrStopped
		case s.stuck() != (act == ActAward):
			return ErrAward
		}
	case ActReset:
		if v.Role != RoleAdmin {
			return ErrForbidden
		}
	case ActChat:
		if v.Role == RoleSpectator || v.Role == "" {
			return ErrForbidden
		}
	case ActWarn:
		if !staff {
			return ErrForbidden
		}
	default:
		return ErrCommand
	}
	return nil
}

var allActions = []string{ActOpen, ActApprove, ActReject, ActOverride, ActRoll, ActPick, ActGame, ActVoid, ActTableEnd,
	ActFinish, ActAward, ActReset, ActChat, ActWarn}

func (s State) Can(v Viewer, now time.Time) []string {
	out := []string{}
	for _, act := range allActions {
		if s.allowed(act, v, now) == nil {
			out = append(out, act)
		}
	}
	return out
}

func (s State) Allowed(act string, v Viewer, now time.Time) error { return s.allowed(act, v, now) }

func (s State) teamID(side string) *int64 {
	id := s.Match.TeamA
	if side == SideB {
		id = s.Match.TeamB
	}
	return &id
}

func actingSide(cmd Command, a Actor) (string, error) {
	switch a.Role {
	case RoleTeam:
		if cmd.Team != "" && cmd.Team != a.Side {
			return "", ErrForbidden
		}
		return a.Side, nil
	case RoleAdmin:
		if cmd.Team != SideA && cmd.Team != SideB {
			return "", ErrTeam
		}
		return cmd.Team, nil
	}
	return "", ErrForbidden
}

func event(typ string, team *int64, account *int64, now time.Time, p any) Event {
	b, err := json.Marshal(p)
	if err != nil {
		panic(err)
	}
	return Event{Type: typ, Team: team, Account: account, Payload: b, At: now.UTC()}
}

func (s State) late(d Deck) bool {
	start := s.start()
	return start != nil && d.SubmittedAt != nil && d.SubmittedAt.After(start.Add(-ListsBefore))
}

func (s State) Late(d Deck) bool { return s.late(d) }

func (s State) deckP(d Deck) deckP {
	return deckP{Deck: d.ID, Team: s.sides[d.ID], Slot: d.Slot}
}

func text(v string) (string, bool) {
	v = strings.TrimSpace(v)
	return v, utf8.RuneCountInString(v) <= maxText
}

// Validate turns cmd by actor into the events to append, the server's own
// follow-ups (roll_result, reveal, seated, decider_open, decider_seated)
// included, numbered after s.Seq.
func Validate(s State, cmd Command, actor Actor, now time.Time) ([]Event, error) {
	if err := s.allowed(cmd.Type, actor.Viewer, now); err != nil {
		return nil, err
	}
	by := &actor.Account
	var e Event
	switch cmd.Type {
	case ActOpen:
		e = event(EvOpen, nil, by, now, struct{}{})
	case ActApprove, ActReject:
		d, ok := s.decks[cmd.Deck]
		if !ok {
			return nil, ErrDeck
		}
		team := &d.TeamID
		rev := s.review(d.ID)
		if cmd.Type == ActApprove {
			if rev.Status == StatusApproved {
				return nil, ErrUnchanged
			}
			e = event(EvDeckApprove, team, by, now, s.deckP(d))
			break
		}
		reason, ok := text(cmd.Reason)
		if !ok || reason == "" {
			return nil, ErrReason
		}
		if rev.Status == StatusRejected && rev.Reason != nil && *rev.Reason == reason {
			return nil, ErrUnchanged
		}
		p := s.deckP(d)
		p.Reason = reason
		e = event(EvDeckReject, team, by, now, p)
	case ActOverride:
		note, ok := text(cmd.Note)
		if !ok {
			return nil, ErrReason
		}
		e = event(EvDeckOverride, nil, by, now, overrideP{note})
	case ActRoll:
		side, err := actingSide(cmd, actor)
		if err != nil {
			return nil, err
		}
		if s.rolled(side) {
			return nil, ErrRolled
		}
		v := cmd.Value
		if v == 0 {
			v = Roll()
		}
		if v < 1 || v > 20 {
			return nil, ErrPayload
		}
		e = event(EvRoll, s.teamID(side), by, now, rollP{side, s.currentRound(), v})
	case ActPick:
		side, err := actingSide(cmd, actor)
		if err != nil {
			return nil, err
		}
		round := s.pickRound(s.phaseAt(now))
		if cmd.Round != round {
			return nil, ErrRound
		}
		table := 0
		if round == RoundDecider {
			table = s.OpenDecider
			if cmd.Table != 0 && cmd.Table != table {
				return nil, ErrTable
			}
		}
		d, ok := s.decks[cmd.Deck]
		switch {
		case !ok || s.sides[d.ID] != side:
			return nil, ErrDeck
		case round != RoundDecider && !s.Override && s.review(d.ID).Status != StatusApproved:
			return nil, ErrDeck
		case round == RoundCounter && s.Start[side] == d.ID:
			return nil, ErrSameDeck
		}
		e = event(EvPick, s.teamID(side), by, now, pickP{round, table, d.ID, side})
	case ActGame:
		i := s.tableIndex(cmd.Table)
		if i < 0 {
			return nil, ErrTable
		}
		t := s.Tables[i]
		switch {
		case cmd.Game < 1 || cmd.Game > 2 || (t.No > 3 && cmd.Game != 1):
			return nil, ErrGame
		case cmd.Winner != SideA && cmd.Winner != SideB && cmd.Winner != "draw":
			return nil, ErrWinner
		case cmd.Winner == "draw" && !cmd.Overtime:
			return nil, ErrWinner
		}
		if old := t.game(cmd.Game); old != nil {
			switch {
			case actor.Role == RoleTeam:
				return nil, ErrReported
			case old.Winner == cmd.Winner && old.Overtime == cmd.Overtime:
				return nil, ErrUnchanged
			case s.laterDecider(t.No):
				return nil, ErrDeciderOpen
			}
		} else if t.Done() || (cmd.Game == 2 && t.game(1) == nil) {
			return nil, ErrGame
		}
		e = event(EvGame, nil, by, now, gameP{t.No, cmd.Game, cmd.Winner, cmd.Overtime})
	case ActVoid:
		i := s.tableIndex(cmd.Table)
		if i < 0 {
			return nil, ErrTable
		}
		t := s.Tables[i]
		switch {
		case len(t.Games) == 0 || t.Games[len(t.Games)-1].No != cmd.Game:
			return nil, ErrGame
		case s.laterDecider(t.No):
			return nil, ErrDeciderOpen
		}
		e = event(EvGameVoid, nil, by, now, voidP{t.No, cmd.Game})
	case ActTableEnd:
		i := s.tableIndex(cmd.Table)
		if i < 0 {
			return nil, ErrTable
		}
		t := s.Tables[i]
		if !t.canEnd() {
			return nil, ErrTableEnd
		}
		e = event(EvTableEnd, nil, by, now, tableP{t.No})
	case ActFinish:
		a, b := s.Score()
		e = event(EvFinish, nil, by, now, finishP{ScoreA: a, ScoreB: b})
	case ActAward:
		if cmd.Team != SideA && cmd.Team != SideB {
			return nil, ErrTeam
		}
		a, b := s.Score()
		if cmd.Team == SideA {
			a++
		} else {
			b++
		}
		e = event(EvFinish, nil, by, now, finishP{ScoreA: a, ScoreB: b, Award: cmd.Team})
	case ActWarn:
		if cmd.Team != SideA && cmd.Team != SideB {
			return nil, ErrTeam
		}
		e = event(EvWarning, s.teamID(cmd.Team), by, now, warningP{cmd.Warning, cmd.Team, cmd.Player, cmd.PlayerName,
			cmd.Category, cmd.CategoryName})
	default:
		return nil, ErrCommand
	}
	evs := []Event{e}
	for {
		evs[len(evs)-1].Seq = s.Seq + int64(len(evs))
		next, err := s.with(evs, now)
		if err != nil {
			return nil, err
		}
		f := next.followUp(now)
		if f == nil {
			return evs, nil
		}
		evs = append(evs, *f)
	}
}

func (s State) with(evs []Event, now time.Time) (State, error) {
	r := s.room
	r.Events = append(slices.Clip(r.Events), evs...)
	return Replay(r, now)
}

func (s State) seat(deck int64) (player int64, inks string) {
	d := s.decks[deck]
	return d.PlayerID, d.Inks
}

// followUp is the next event the server writes by itself, if any.
func (s State) followUp(now time.Time) *Event {
	sys := func(typ string, p any) *Event {
		e := event(typ, nil, nil, now, p)
		return &e
	}
	both := func(k string) (int64, int64, bool) {
		a, okA := s.picks[k][SideA]
		b, okB := s.picks[k][SideB]
		return a, b, okA && okB
	}
	switch s.phaseAt(now) {
	case PhaseRoll:
		if n := len(s.Rolls); n > 0 && !s.Rolls[n-1].Done && s.Rolls[n-1].A != nil && s.Rolls[n-1].B != nil {
			r := s.Rolls[n-1]
			p := rollResultP{Round: n, A: *r.A, B: *r.B}
			if *r.A != *r.B {
				w := SideA
				if *r.B > *r.A {
					w = SideB
				}
				p.Winner = &w
			}
			return sys(EvRollResult, p)
		}
	case PhasePickStart:
		if a, b, ok := both(RoundStart); ok {
			return sys(EvReveal, revealP{RoundStart, revealSide{a, s.decks[a].Slot}, revealSide{b, s.decks[b].Slot}})
		}
	case PhasePickCounter:
		ca, cb, ok := both(RoundCounter)
		if !ok {
			return nil
		}
		remaining := func(side string, used ...int64) int64 {
			for _, d := range s.sideDecks(side) {
				if !slices.Contains(used, d.ID) {
					return d.ID
				}
			}
			return 0
		}
		sa, sb := s.Start[SideA], s.Start[SideB]
		ra, rb := remaining(SideA, sa, ca), remaining(SideB, sb, cb)
		winnerA := s.RollWinner == SideA
		var p seatedP
		for i, pair := range [][2]int64{{sa, cb}, {ca, sb}, {ra, rb}} {
			t := seatP{No: i + 1, DeckA: pair[0], DeckB: pair[1], AOnPlayG1: winnerA == (i != 1)}
			t.PlayerA, t.InkA = s.seat(pair[0])
			t.PlayerB, t.InkB = s.seat(pair[1])
			p.Tables = append(p.Tables, t)
		}
		return sys(EvSeated, p)
	case PhaseDeciderPick:
		a, b, ok := both(pickKey(RoundDecider, s.OpenDecider))
		if !ok {
			return nil
		}
		p := deciderSeatedP{Table: s.OpenDecider, DeckA: a, DeckB: b,
			AOnPlay: (s.RollWinner == SideA) == (s.OpenDecider%2 == 0)}
		p.PlayerA, p.InkA = s.seat(a)
		p.PlayerB, p.InkB = s.seat(b)
		return sys(EvDeciderSeated, p)
	case PhaseReview:
		a, b := s.Score()
		if next := s.lastTable() + 1; s.Match.Knockout() && a == b && next <= MaxTables {
			return sys(EvDeciderOpen, tableP{next})
		}
	}
	return nil
}

// Result is the tables as played so far; complete once the judge finished.
func (s State) Result() (tables []Table, complete bool) {
	return s.Tables, s.Finished
}

// Gates are the times the room moves on by itself; nil for an undated match.
type Gates struct {
	Lists, Prep, Seeding, Start *time.Time
}

func (s State) Gates() Gates {
	start := s.start()
	if start == nil {
		return Gates{}
	}
	at := func(d time.Duration) *time.Time {
		t := start.Add(-d)
		return &t
	}
	return Gates{at(ListsBefore), at(PrepBefore), at(SeedingBefore), at(0)}
}

// NextChange is the next gate after the replay's now, when views change
// without an event.
func (s State) NextChange() *time.Time {
	if s.Finished || s.Opened || s.Match.HasResult {
		return nil
	}
	g := s.Gates()
	for _, t := range []*time.Time{g.Lists, g.Prep, g.Seeding, g.Start} {
		if t != nil && t.After(s.now) {
			return t
		}
	}
	return nil
}

func (s State) Events() []Event { return s.events }

func (s State) DeckSide(deck int64) string { return s.sides[deck] }
