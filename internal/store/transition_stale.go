package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"inkwell/internal/league"
)

// A frozen transition keeps its snapshot even when a later correction, a
// point deduction or a reopened result changes the source season's tables.
// Such a snapshot is stale: the page warns and publication waits until the
// transition is discarded and frozen anew.

var ErrTransitionStale = errors.New("the source season's tables changed since they were frozen")

// BlockStale: the frozen tables no longer match the source season.
const BlockStale = "stale"

// Why a frozen snapshot no longer matches its source season.
const (
	StaleChanged    = "changed"    // a correction or deduction changed a row
	StaleIncomplete = "incomplete" // a regular-season result is no longer published
	StaleHeld       = "held"       // a duel is held for a league decision
)

type TransitionStale struct {
	Reason string
	// Teams whose frozen row differs from the current table, by current name.
	Teams []string
}

// sourceTablesNow are from's regular-season tables as CreateTransition would
// freeze them now; ok is false for a format it can't freeze.
func (s *Store) sourceTablesNow(ctx context.Context, q querier, from int64) (tables frozenTables, ok bool, err error) {
	format, err := seasonCompetitionFormat(ctx, q, from)
	if err != nil {
		return tables, false, err
	}
	ids, err := seasonTeamIDs(ctx, q, from)
	if err != nil {
		return tables, false, err
	}
	switch format {
	case league.FormatLegacy:
		tables, err = s.legacySourceTables(ctx, q, from, ids)
	case league.FormatDACH2027:
		tables, err = s.dachSourceTables(ctx, q, from, ids)
	default:
		return tables, false, nil
	}
	return tables, true, err
}

// transitionStale compares an unpublished transition's snapshot with the
// source season's current tables; nil when they agree or can't be compared.
func (s *Store) transitionStale(ctx context.Context, q querier, t TransitionAdmin) (*TransitionStale, error) {
	if t.Published != nil {
		return nil, nil
	}
	var snapshot string
	if err := q.QueryRowContext(ctx, "SELECT standings FROM league_transitions WHERE id = ?", t.ID).Scan(&snapshot); err != nil {
		return nil, err
	}
	var frozen frozenTables
	if err := json.Unmarshal([]byte(snapshot), &frozen); err != nil {
		return nil, fmt.Errorf("league_transitions.standings of %d: %w", t.ID, err)
	}
	now, ok, err := s.sourceTablesNow(ctx, q, t.From.ID)
	switch {
	case errors.Is(err, ErrSourceIncomplete):
		return &TransitionStale{Reason: StaleIncomplete, Teams: []string{}}, nil
	case errors.Is(err, ErrSourceHeld):
		return &TransitionStale{Reason: StaleHeld, Teams: []string{}}, nil
	case err != nil:
		return nil, err
	case !ok:
		return nil, nil
	}
	var changed []int64
	for _, pair := range [][2][]frozenRow{{frozen.Division1, now.Division1}, {frozen.Division2, now.Division2}} {
		was := map[int64]frozenRow{}
		for _, r := range pair[0] {
			was[r.TeamID] = r
		}
		for _, r := range pair[1] {
			r.slug = ""
			if old, ok := was[r.TeamID]; !ok || !reflect.DeepEqual(old, r) {
				changed = append(changed, r.TeamID)
			}
			delete(was, r.TeamID)
		}
		for id := range was {
			changed = append(changed, id)
		}
	}
	if len(changed) == 0 {
		return nil, nil
	}
	names, err := teamNames(ctx, q, changed)
	if err != nil {
		return nil, err
	}
	return &TransitionStale{Reason: StaleChanged, Teams: names}, nil
}

func teamNames(ctx context.Context, q querier, ids []int64) ([]string, error) {
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, "SELECT name FROM teams WHERE id IN (SELECT value FROM json_each(?)) ORDER BY name", string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// withStale marks a stale transition for the admin page.
func (s *Store) withStale(ctx context.Context, q querier, t *TransitionAdmin) error {
	stale, err := s.transitionStale(ctx, q, *t)
	if err != nil || stale == nil {
		return err
	}
	t.Stale = stale
	if !slices.Contains(t.Blockers, BlockStale) {
		t.Blockers = append(t.Blockers, BlockStale)
	}
	return nil
}

// checkTransitionFresh refuses to publish a stale snapshot.
func (s *Store) checkTransitionFresh(ctx context.Context, q querier, t TransitionAdmin) error {
	stale, err := s.transitionStale(ctx, q, t)
	if err != nil {
		return err
	}
	if stale != nil {
		return fmt.Errorf("%w: %s", ErrTransitionStale, stale.Reason)
	}
	return nil
}
