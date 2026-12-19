package api

import (
	"testing"

	"inkwell/internal/draft"
	"inkwell/internal/store"
)

func TestDuelConfirmationRefusals(t *testing.T) {
	for _, tc := range []struct {
		cause  error
		status int
		field  string
	}{
		{draft.ErrSameConfirmer, 409, ""},
		{store.ErrConfirmReason, 400, "note"},
	} {
		err := duelError(&store.DuelRefusal{Err: tc.cause})
		got, ok := err.(*Error)
		if !ok || got.Status != tc.status || got.Field != tc.field {
			t.Errorf("%v mapped to %#v", tc.cause, err)
		}
	}
}
