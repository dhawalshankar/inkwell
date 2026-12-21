// Package draft is the live draft room (Phase 4) as a pure state machine:
// Replay folds a match's room_events into a State, Validate turns a command
// into the events to append, and Project shows a State to one viewer.
package draft

import (
	"encoding/json"
	"errors"
	"time"
)

const MaxTables = 9

// Regelwerk §3.2 (1)-(2) and the seeding decided for open question 2.
const (
	ListsBefore   = 60 * time.Minute
	PrepBefore    = 30 * time.Minute
	SeedingBefore = 10 * time.Minute
)

const (
	PhaseWaiting     = "waiting"
	PhaseCheck       = "check"
	PhasePreparation = "preparation"
	PhaseRoll        = "roll"
	PhasePickStart   = "pick_start"
	PhasePickCounter = "pick_counter"
	PhasePlaying     = "playing"
	PhaseDeciderPick = "decider_pick"
	PhaseReview      = "review"
	PhaseFinished    = "finished"
)

const (
	EvOpen          = "open"
	EvDeckApprove   = "deck_approve"
	EvDeckReject    = "deck_reject"
	EvDeckResubmit  = "deck_resubmit"
	EvDeckOverride  = "deck_override"
	EvRoll          = "roll"
	EvRollResult    = "roll_result"
	EvPick          = "pick"
	EvReveal        = "reveal"
	EvSeated        = "seated"
	EvGame          = "game"
	EvGameVoid      = "game_void"
	EvTableEnd      = "table_end"
	EvDeciderOpen   = "decider_open"
	EvDeciderSeated = "decider_seated"
	EvWarning       = "warning"
	EvFinish        = "finish"
	EvReset         = "reset"
)

const (
	ActOpen     = "open"
	ActApprove  = "approve"
	ActReject   = "reject"
	ActOverride = "override"
	ActRoll     = "roll"
	ActPick     = "pick"
	ActGame     = "game"
	ActVoid     = "void"
	ActTableEnd = "table_end"
	ActFinish   = "finish"
	// Finishes a knockout still level after MaxTables: Team gets the last
	// decider's game.
	ActAward = "award"
	ActReset = "reset"
	ActChat  = "chat"
	ActWarn  = "warn"
)

const (
	RoleSpectator = "spectator"
	RoleTeam      = "team"
	RoleJudge     = "judge"
	RoleAdmin     = "admin"
)

const (
	RoundStart   = "start"
	RoundCounter = "counter"
	RoundDecider = "decider"
)

const (
	SideA = "a"
	SideB = "b"
)

type Event struct {
	Seq     int64
	Type    string
	Team    *int64
	Account *int64
	Payload json.RawMessage
	At      time.Time
}

type Match struct {
	ID, SeasonID, TeamA, TeamB int64
	Stage                      string
	MatchdayNo                 *int
	ScheduledAt                *time.Time
	JudgeID                    *int64
	HasResult, IsLive          bool
	Published                  bool
	// The competition format pinned to the match: "" is the S2/S3 room this
	// file describes, FormatDACH2027 the duel in dach2027.go.
	Format string
}

func (m Match) Knockout() bool { return m.Stage != "regular" }

type Deck struct {
	ID, TeamID, PlayerID int64
	Slot                 int
	Inks                 string
	Player, PlayerSlug   string
	List                 string
	SubmittedAt          *time.Time
	Approved, Rejected   bool
	Reason               *string
}

type Team struct {
	ID         int64
	Slug, Name string
}

type Room struct {
	Match        Match
	TeamA, TeamB Team
	Decks        []Deck
	Events       []Event
}

// Viewer is who looks at a room: Side is "a" or "b" for a team, else "".
type Viewer struct {
	Role string
	Side string
}

type Actor struct {
	Account int64
	Viewer
}

// Command is one action in the room; only the fields of its Type are read.
// Team is the side an admin acts for.
type Command struct {
	Type     string
	Team     string
	Deck     int64
	Reason   string
	Note     string
	Round    string
	Table    int
	Game     int
	Winner   string
	Overtime bool
	// A d20 roll; 0 rolls one with Roll.
	Value int
	// Filled in by the store for ActWarn once the warning exists.
	Warning      int64
	Player       *int64
	PlayerName   *string
	Category     int64
	CategoryName string
}

var (
	ErrForbidden    = errors.New("draft: not allowed for this viewer")
	ErrPhase        = errors.New("draft: not possible in this phase")
	ErrCommand      = errors.New("draft: unknown command")
	ErrTeam         = errors.New("draft: name the team acted for")
	ErrOpened       = errors.New("draft: room is already open")
	ErrDeck         = errors.New("draft: no such deck for this team")
	ErrUnchanged    = errors.New("draft: deck already has this status")
	ErrReason       = errors.New("draft: a rejection needs a reason")
	ErrOverride     = errors.New("draft: override needs three decks per team")
	ErrOverridden   = errors.New("draft: seeding is already overridden")
	ErrRolled       = errors.New("draft: team already rolled this round")
	ErrRound        = errors.New("draft: not this pick round")
	ErrSameDeck     = errors.New("draft: deck is already at a table")
	ErrTable        = errors.New("draft: no such table")
	ErrGame         = errors.New("draft: no such game")
	ErrReported     = errors.New("draft: game is already reported")
	ErrWinner       = errors.New("draft: winner must be a, b or draw (draw only in overtime)")
	ErrTableEnd     = errors.New("draft: a table ends after one game only if it went to overtime")
	ErrDeciderOpen  = errors.New("draft: a later decider is already open")
	ErrStopped      = errors.New("draft: an admin took the match off live")
	ErrAward        = errors.New("draft: award only a knockout still level after the last decider")
	ErrPayload      = errors.New("draft: bad event payload")
	ErrUnknownEvent = errors.New("draft: unknown event type")
	ErrFormat       = errors.New("draft: the match uses another competition format")
)
