package api

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"inkwell/internal/draft"
	"inkwell/internal/store"
)

// roomHub fans a draft room's changes out to its SSE streams in this
// process. Each change loads the room once; every stream projects it for
// its own viewer.

const (
	maxRoomStreams  = 200
	maxTotalStreams = 1000
	maxIPStreams    = 8
	// A room that failed to load is tried again after this long.
	refreshRetry = 5 * time.Second
	// A gate timer fires this much after the gate, so the replay is past it.
	gateSlack = 50 * time.Millisecond
)

var errHubFull = errors.New("too many room streams")

type roomSnap struct {
	room  draft.Room
	state draft.State
	// Set instead of room and state for a dach2027 match.
	duel *duelSnap
	seq  int64
	// Counts the room's refreshes; a gate passing refreshes without a new seq.
	gen int64
	at  time.Time
}

type roomChat struct {
	msg     *store.ChatMessage
	deleted int64
}

type roomSub struct {
	wake chan struct{}
	// Closed by end when the stream has to stop.
	gone chan struct{}
	end  func()
	chat chan roomChat
	ip   string
}

type hubRoom struct {
	subs  map[*roomSub]struct{}
	snap  *roomSnap
	timer *time.Timer
}

type duelSnap struct {
	room  draft.DuelRoom
	state draft.DuelState
}

type roomHub struct {
	load func(ctx context.Context, id int64) (draft.Room, error)
	// Loads a duel at now; nil: duels aren't streamed.
	loadDuel func(ctx context.Context, id int64, now time.Time) (draft.DuelRoom, error)
	now      func() time.Time

	mu     sync.Mutex
	rooms  map[int64]*hubRoom
	total  int
	perIP  map[string]int
	closed bool
	done   chan struct{}
	// Counts Reloads: what was loaded before one is outdated.
	epoch int
}

func newRoomHub(load func(context.Context, int64) (draft.Room, error), now func() time.Time) *roomHub {
	return &roomHub{load: load, now: now, rooms: map[int64]*hubRoom{}, perIP: map[string]int{}, done: make(chan struct{})}
}

func (h *roomHub) subscribe(id int64, ip string) (*roomSub, error) {
	h.mu.Lock()
	hr := h.rooms[id]
	if h.closed || h.total >= maxTotalStreams || h.perIP[ip] >= maxIPStreams || (hr != nil && len(hr.subs) >= maxRoomStreams) {
		h.mu.Unlock()
		return nil, errHubFull
	}
	if hr == nil {
		hr = &hubRoom{subs: map[*roomSub]struct{}{}}
		h.rooms[id] = hr
	}
	gone := make(chan struct{})
	sub := &roomSub{gone: gone, end: sync.OnceFunc(func() { close(gone) }), wake: make(chan struct{}, 1), chat: make(chan roomChat, 16), ip: ip}
	hr.subs[sub] = struct{}{}
	h.total++
	h.perIP[ip]++
	fresh := hr.snap == nil
	h.mu.Unlock()
	if fresh {
		h.refresh(id)
	}
	return sub, nil
}

func (h *roomHub) unsubscribe(id int64, sub *roomSub) {
	h.mu.Lock()
	defer h.mu.Unlock()
	hr := h.rooms[id]
	if hr == nil {
		return
	}
	if _, ok := hr.subs[sub]; ok {
		delete(hr.subs, sub)
		h.total--
		if h.perIP[sub.ip]--; h.perIP[sub.ip] <= 0 {
			delete(h.perIP, sub.ip)
		}
	}
	if len(hr.subs) == 0 {
		if hr.timer != nil {
			hr.timer.Stop()
		}
		delete(h.rooms, id)
	}
}

// Notify tells the room's streams that it changed.
func (h *roomHub) Notify(id int64) {
	h.mu.Lock()
	_, watched := h.rooms[id]
	h.mu.Unlock()
	if watched {
		h.refresh(id)
	}
}

// Reload ends every stream after the database was replaced: rooms and event
// numbers start over there, so a stream can't go on where it was.
func (h *roomHub) Reload() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.epoch++
	for _, hr := range h.rooms {
		hr.snap = nil
		for sub := range hr.subs {
			sub.end()
		}
	}
}

// load reads the room as its pinned format says: a legacy room, or a duel.
func (h *roomHub) snap(id int64) (*roomSnap, error) {
	ctx := context.Background()
	r, err := h.load(ctx, id)
	if err != nil {
		return nil, err
	}
	now := h.now()
	if r.Match.Format == draft.FormatDACH2027 {
		if h.loadDuel == nil {
			return nil, draft.ErrFormat
		}
		dr, err := h.loadDuel(ctx, id, now)
		if err != nil {
			return nil, err
		}
		st, err := draft.ReplayDuel(dr, now)
		if err != nil {
			return nil, err
		}
		return &roomSnap{duel: &duelSnap{dr, st}, seq: st.Seq}, nil
	}
	st, err := draft.Replay(r, now)
	if err != nil {
		return nil, err
	}
	return &roomSnap{room: r, state: st, seq: st.Seq}, nil
}

func (s *roomSnap) nextChange() *time.Time {
	if s.duel != nil {
		return s.duel.state.NextChange()
	}
	return s.state.NextChange()
}

func (h *roomHub) refresh(id int64) {
	h.mu.Lock()
	epoch := h.epoch
	h.mu.Unlock()
	next, err := h.snap(id)
	h.mu.Lock()
	defer h.mu.Unlock()
	hr := h.rooms[id]
	if hr == nil || h.closed || h.epoch != epoch {
		return
	}
	if err != nil {
		log.Printf("room %d: %v", id, err)
		h.arm(hr, id, refreshRetry)
		return
	}
	h.install(hr, id, next)
}

// offerEvery is how often a stream's own reload of a duel may replace the
// room's snapshot without a new event.
var offerEvery = time.Minute

// offer hands the hub a duel a stream just loaded itself, so a roster or
// grant change that wrote no event reaches every stream, at most once per
// offerEvery. It returns the snapshot the stream is to send and the gen that
// marks it sent; gen is -1 when the hub doesn't hold it.
func (h *roomHub) offer(id int64, next *roomSnap) (*roomSnap, int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	hr := h.rooms[id]
	if hr == nil || h.closed {
		return next, -1
	}
	cur := hr.snap
	if cur != nil && cur.duel != nil && cur.seq > next.seq {
		return cur, cur.gen
	}
	if cur == nil || cur.duel == nil || next.seq > cur.seq || h.now().Sub(cur.at) >= offerEvery {
		if h.install(hr, id, next) {
			return next, next.gen
		}
		return next, -1
	}
	return next, cur.gen
}

// install makes next the room's snapshot and wakes its streams; an older
// room never wins over a newer one, as concurrent refreshes may finish out
// of order. h.mu is held.
func (h *roomHub) install(hr *hubRoom, id int64, next *roomSnap) bool {
	if hr.snap != nil && hr.snap.seq > next.seq {
		return false
	}
	next.at = h.now()
	if hr.snap != nil {
		next.gen = hr.snap.gen + 1
	}
	hr.snap = next
	h.arm(hr, id, 0)
	if at := next.nextChange(); at != nil {
		h.arm(hr, id, max(at.Sub(h.now()), time.Second)+gateSlack)
	}
	for sub := range hr.subs {
		select {
		case sub.wake <- struct{}{}:
		default:
		}
	}
	return true
}

// arm sets the room's refresh timer to fire after wait; 0 stops it. h.mu is held.
func (h *roomHub) arm(hr *hubRoom, id int64, wait time.Duration) {
	if hr.timer != nil {
		hr.timer.Stop()
		hr.timer = nil
	}
	if wait > 0 {
		hr.timer = time.AfterFunc(wait, func() { h.Notify(id) })
	}
}

func (h *roomHub) snapshot(id int64) *roomSnap {
	h.mu.Lock()
	defer h.mu.Unlock()
	if hr := h.rooms[id]; hr != nil {
		return hr.snap
	}
	return nil
}

func (h *roomHub) chat(id int64, c roomChat) {
	h.mu.Lock()
	defer h.mu.Unlock()
	hr := h.rooms[id]
	if hr == nil {
		return
	}
	for sub := range hr.subs {
		select {
		case sub.chat <- c:
		default:
		}
	}
}

// Close ends every stream; new ones are refused.
func (h *roomHub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	for _, hr := range h.rooms {
		if hr.timer != nil {
			hr.timer.Stop()
		}
	}
	close(h.done)
}
