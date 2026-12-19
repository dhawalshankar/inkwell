package draft

import (
	"errors"
	"slices"
	"strconv"
	"strings"
)

// DuelObserver is someone a team may send to watch its side of a table
// (season-4.md §3): a roster player keyed "player:12", or an off-roster
// manager or staff account keyed "account:7". The store lists them as of the
// room's now. Watching grants nothing else: no lineup, seat, report or
// confirmation right comes from it.
type DuelObserver struct {
	Key    string
	TeamID int64
	// A player or display name, never an email.
	Name string
	// Why the team may send them: roster, manager, deputy, staff.
	Kinds []string
	// Serves both teams of the match, so may watch for neither.
	Conflict bool
}

var (
	ErrObserverConflict = errors.New("draft: observer serves both teams")
	// An appointed observer is no longer one the team may send (a revoked
	// grant, a roster departure, a new conflict): appoint another first.
	ErrObserverLapsed = errors.New("draft: appointed observer may no longer watch")
)

func PlayerObserver(id int64) string { return "player:" + strconv.FormatInt(id, 10) }

// ObserverPlayer is the player a key names, 0 for an account.
func ObserverPlayer(key string) int64 {
	raw, ok := strings.CutPrefix(key, "player:")
	if !ok {
		return 0
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

func validObserverKey(key string) bool {
	kind, raw, ok := strings.Cut(key, ":")
	if !ok || (kind != "player" && kind != "account") {
		return false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	return err == nil && id > 0 && strconv.FormatInt(id, 10) == raw
}

type observerP struct {
	Team     string `json:"team"`
	Table    int    `json:"table"`
	Observer string `json:"observer,omitempty"`
	// Events written before observer keys name a roster player only; new
	// events for a player repeat it, so older readers still see them.
	Player int64 `json:"player,omitempty"`
}

func (p observerP) key() string {
	if p.Observer != "" {
		return p.Observer
	}
	if p.Player != 0 {
		return PlayerObserver(p.Player)
	}
	return ""
}

func (t DuelTable) observer(side string) string {
	if side == SideA {
		return t.ObserverA
	}
	return t.ObserverB
}

func (t *DuelTable) setObserver(side, key string) {
	if side == SideA {
		t.ObserverA = key
	} else {
		t.ObserverB = key
	}
}

// mayObserve is whether side may send key to a table now.
func (s DuelState) mayObserve(side, key string) error {
	if s.observerConflicts[key] {
		return ErrObserverConflict
	}
	if o, ok := s.observers[key]; !ok || o.TeamID != s.room.teamOf(side) {
		return ErrObserver
	}
	return nil
}

// ObserverLapsed: t's observer for side was appointed but may no longer watch.
func (s DuelState) ObserverLapsed(t DuelTable, side string) bool {
	key := t.observer(side)
	return key != "" && s.mayObserve(side, key) != nil
}

// observes: key watches a table of round, on either side, other than except.
func observes(tables []DuelTable, key string, round, except int) bool {
	return key != "" && slices.ContainsFunc(tables, func(t DuelTable) bool {
		return t.No != except && t.Round() == round && (t.ObserverA == key || t.ObserverB == key)
	})
}

// playsAt: key is a player seated at a table of round, on either side.
func playsAt(tables []DuelTable, key string, round int) bool {
	p := ObserverPlayer(key)
	return p != 0 && slices.ContainsFunc(tables, func(t DuelTable) bool {
		return t.Round() == round && (t.PlayerA == p || t.PlayerB == p)
	})
}

func (s DuelState) observerCommand(cmd DuelCommand, side string) (any, error) {
	t := s.table(cmd.Table)
	if t == nil || t.No > DuelTables {
		return nil, ErrTable
	}
	key := cmd.Observer
	if key == "" && cmd.Player != 0 {
		key = PlayerObserver(cmd.Player)
	}
	if !validObserverKey(key) {
		return nil, ErrObserver
	}
	if t.StartedAt != nil {
		return nil, ErrStarted
	}
	if err := s.mayObserve(side, key); err != nil {
		return nil, err
	}
	if t.observer(side) == key {
		return nil, ErrUnchanged
	}
	if playsAt(s.Tables, key, t.Round()) || observes(s.Tables, key, t.Round(), t.No) {
		return nil, ErrObserver
	}
	next := slices.Clone(s.Tables)
	for i := range next {
		if next[i].No == t.No {
			next[i].setObserver(side, key)
		}
	}
	if !seatable(next, side, s.unseated(side)) {
		return nil, ErrObserver
	}
	p := observerP{Team: side, Table: t.No, Observer: key, Player: ObserverPlayer(key)}
	return p, nil
}

// observerName is who key is, for those who may see a table's observers.
func (s DuelState) observerName(key string) (name, slug string) {
	if p := ObserverPlayer(key); p != 0 {
		if m, ok := s.members[p]; ok {
			return m.Name, m.Slug
		}
	}
	if o, ok := s.observers[key]; ok {
		return o.Name, ""
	}
	return s.room.ObserverNames[key], ""
}

// DuelObserverJSON is a table side's observer. Key, which the observer
// control sends back, goes to the observer's own team and admins only.
type DuelObserverJSON struct {
	Name   string `json:"name"`
	Slug   string `json:"slug,omitempty"`
	Key    string `json:"key,omitempty"`
	Lapsed bool   `json:"lapsed,omitempty"`
}

func (s DuelState) observerJSON(t DuelTable, side string, a DuelActor) *DuelObserverJSON {
	key := t.observer(side)
	if key == "" {
		return nil
	}
	out := &DuelObserverJSON{Lapsed: t.StartedAt == nil && s.ObserverLapsed(t, side)}
	out.Name, out.Slug = s.observerName(key)
	if a.own(side) {
		out.Key = key
	}
	return out
}

// ObserverCandidates are whom side may send now, conflicts left out.
func (s DuelState) ObserverCandidates(side string) []DuelObserver {
	out := []DuelObserver{}
	for _, o := range s.room.Observers {
		if !o.Conflict && o.TeamID == s.room.teamOf(side) && !s.observerConflicts[o.Key] {
			out = append(out, o)
		}
	}
	return out
}
