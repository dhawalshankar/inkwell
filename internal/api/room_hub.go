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
	// Counts the room's refreshes; a gate passing refreshes without a new seq.
	gen int64
}

type roomChat struct {
	msg     *store.ChatMessage
	deleted int64
}

type roomSub struct {
	wake chan struct{}
	chat chan roomChat
	ip   string
}

type hubRoom struct {
	subs  map[*roomSub]struct{}
	snap  *roomSnap
	timer *time.Timer
}

type roomHub struct {
	load func(ctx context.Context, id int64) (draft.Room, error)
	now  func() time.Time

	mu     sync.Mutex
	rooms  map[int64]*hubRoom
	total  int
	perIP  map[string]int
	closed bool
	done   chan struct{}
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
	sub := &roomSub{wake: make(chan struct{}, 1), chat: make(chan roomChat, 16), ip: ip}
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

func (h *roomHub) refresh(id int64) {
	r, err := h.load(context.Background(), id)
	var st draft.State
	if err == nil {
		st, err = draft.Replay(r, h.now())
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	hr := h.rooms[id]
	if hr == nil || h.closed {
		return
	}
	if err != nil {
		log.Printf("room %d: %v", id, err)
		h.arm(hr, id, refreshRetry)
		return
	}
	// Concurrent refreshes may finish out of order; an older room never wins.
	if hr.snap != nil && hr.snap.state.Seq > st.Seq {
		return
	}
	var gen int64
	if hr.snap != nil {
		gen = hr.snap.gen + 1
	}
	hr.snap = &roomSnap{r, st, gen}
	h.arm(hr, id, 0)
	if at := st.NextChange(); at != nil {
		h.arm(hr, id, max(at.Sub(h.now()), time.Second)+gateSlack)
	}
	for sub := range hr.subs {
		select {
		case sub.wake <- struct{}{}:
		default:
		}
	}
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
