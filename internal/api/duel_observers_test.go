package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"inkwell/internal/draft"
)

func TestDuelObserverOptions(t *testing.T) {
	f := duelAPI(t)
	type options map[string][]duelObserverOptionJSON
	wantStatus(t, post(t, f.a, "/api/duel/1", duelLineupJSON(0), f.ma...), http.StatusOK, "")
	wantStatus(t, post(t, f.a, "/api/duel/1", duelLineupJSON(10), f.mb...), http.StatusOK, "")
	at(f.a, duelKickoff.Add(-15*time.Minute))
	wantStatus(t, get(t, f.a, "/api/duel/1/observers"), http.StatusForbidden, "")
	wantStatus(t, get(t, f.a, "/api/duel/1/observers", f.plain...), http.StatusForbidden, "")

	own := decode[options](t, get(t, f.a, "/api/duel/1/observers", f.ma...).Body.Bytes())
	if len(own["a"]) != 5 || len(own["b"]) != 0 {
		t.Fatalf("manager's candidates: %+v", own)
	}
	var manager duelObserverOptionJSON
	for _, o := range own["a"] {
		if strings.HasPrefix(o.Key, "account:") {
			manager = o
		} else if o.Slug == "" || len(o.Kinds) != 1 || o.Kinds[0] != "roster" {
			t.Errorf("roster candidate: %+v", o)
		}
	}
	if manager.Key == "" || len(manager.Kinds) != 1 || manager.Kinds[0] != "manager" {
		t.Fatalf("manager candidate: %+v", own["a"])
	}
	if all := decode[options](t, get(t, f.a, "/api/duel/1/observers", f.admin...).Body.Bytes()); len(all["a"]) != 5 || len(all["b"]) != 5 {
		t.Errorf("admin candidates: %+v", all)
	}
	noneOf(t, "opponent's candidates", get(t, f.a, "/api/duel/1/observers", f.mb...).Body.String(), manager.Key, `"p1"`)

	body := fmt.Sprintf(`{"type":"observer","table":1,"observer":%q}`, manager.Key)
	wantStatus(t, post(t, f.a, "/api/duel/1", body, f.mb...), http.StatusBadRequest, "")
	wantStatus(t, post(t, f.a, "/api/duel/1", body, f.ma...), http.StatusOK, "")
	opp := get(t, f.a, "/api/duel/1", f.mb...).Body.String()
	noneOf(t, "opponent's view", opp, manager.Key)
	if v := decode[draft.DuelView](t, []byte(opp)); len(v.Tables) != 1 || v.Tables[0].A.Observer == nil || v.Tables[0].A.Observer.Name != manager.Name {
		t.Errorf("opponent's view of the observer: %+v", v.Tables)
	}
	noneOf(t, "spectator's view", get(t, f.a, "/api/duel/1").Body.String(), manager.Key, manager.Name)
}
