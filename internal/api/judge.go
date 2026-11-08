package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"inkwell/internal/secretbox"
	"inkwell/internal/store"
)

// The judge dashboard (/judge, Phase 5): availability, claiming matches, the
// warnings a judge issued and the shipping address for the judge kit.

func (a *API) routeJudge() {
	judge := func(h handlerFunc) http.Handler { return a.authed("judge", h) }
	a.mux.Handle("GET /api/judge/matches", judge(a.judgeMatches))
	a.mux.Handle("POST /api/judge/matches/{id}/claim", judge(a.mutation(a.judgeClaim)))
	a.mux.Handle("POST /api/judge/matches/{id}/release", judge(a.mutation(a.judgeRelease)))
	a.mux.Handle("GET /api/judge/slots", judge(a.judgeSlots))
	a.mux.Handle("POST /api/judge/slots", judge(a.mutation(a.judgeCreateSlot)))
	a.mux.Handle("POST /api/judge/slots/{id}/delete", judge(a.mutation(a.judgeDeleteSlot)))
	a.mux.Handle("GET /api/judge/warnings", judge(a.judgeWarnings))
	a.mux.Handle("GET /api/judge/kit", judge(a.judgeKit))
	a.mux.Handle("POST /api/judge/kit", judge(a.mutation(a.judgeSaveKit)))
	a.mux.Handle("POST /api/judge/kit/delete", judge(a.mutation(a.judgeDeleteKit)))
}

// WithSecrets turns on what needs INKWELL_SECRET_KEY: the judges' shipping addresses.
func (a *API) WithSecrets(b *secretbox.Box) *API {
	a.secrets = b
	return a
}

func judgeError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoMatch):
		return errMatchNotFound
	case errors.Is(err, store.ErrMatchTaken):
		return Conflict("Dieses Match hat schon einen Judge.")
	case errors.Is(err, store.ErrMatchClosed):
		return Conflict("Dieses Match ist schon vorbei oder gespielt.")
	case errors.Is(err, store.ErrNotJudgeOf):
		return NotFound("Du bist nicht Judge dieses Matches.")
	case errors.Is(err, store.ErrReleaseTooLate):
		return Conflict("Eine Stunde vor Beginn startet der Deckcheck. Ab dann kann nur noch die Ligaleitung den Judge ändern.")
	case errors.Is(err, store.ErrNoSlot):
		return NotFound("Zeitfenster nicht gefunden.")
	case errors.Is(err, store.ErrSlotPast):
		return BadRequest("Das Zeitfenster muss in der Zukunft beginnen.").On("startsAt")
	case errors.Is(err, store.ErrSlotTooLong):
		return BadRequest("Ein Zeitfenster ist höchstens " + strconv.Itoa(int(store.MaxJudgeSlotLength.Hours())) + " Stunden lang.").On("endsAt")
	case errors.Is(err, store.ErrTooManySlots):
		return BadRequest("Du hast schon " + strconv.Itoa(store.MaxJudgeSlots) + " Zeitfenster. Lösch erst ein paar.").On("startsAt")
	case errors.Is(err, store.ErrNoKit):
		return NotFound("Es ist keine Versandadresse hinterlegt.")
	}
	return err
}

type judgeMatchJSON struct {
	ID          int64       `json:"id"`
	Stage       string      `json:"stage"`
	Matchday    *string     `json:"matchday"`
	Division    *int        `json:"division"`
	ScheduledAt *string     `json:"scheduledAt"`
	TeamA       teamRefJSON `json:"teamA"`
	TeamB       teamRefJSON `json:"teamB"`
	HasResult   bool        `json:"hasResult"`
	Fits        bool        `json:"fits"`
	CanRelease  bool        `json:"canRelease"`
}

type judgeMatchesJSON struct {
	Mine []judgeMatchJSON `json:"mine"`
	Open []judgeMatchJSON `json:"open"`
}

func (a *API) toJudgeMatches(list []store.JudgeMatch, mine bool) []judgeMatchJSON {
	out := make([]judgeMatchJSON, len(list))
	for i, m := range list {
		out[i] = judgeMatchJSON{
			ID: m.ID, Stage: m.Stage, Division: m.Division, ScheduledAt: m.ScheduledAt,
			TeamA: teamRefJSON{m.TeamA.Slug, m.TeamA.Name}, TeamB: teamRefJSON{m.TeamB.Slug, m.TeamB.Name},
			HasResult: m.HasResult, Fits: m.Fits, CanRelease: mine && m.CanRelease(a.now()),
		}
		if m.MatchdayNo != nil {
			md := "Spieltag " + strconv.Itoa(*m.MatchdayNo)
			out[i].Matchday = &md
		}
	}
	return out
}

func (a *API) judgeMatches(w http.ResponseWriter, r *http.Request) error {
	mine, open, err := a.store.JudgeMatches(r.Context(), accountFrom(r).ID, a.now())
	if err != nil {
		return err
	}
	writeJSON(w, judgeMatchesJSON{a.toJudgeMatches(mine, true), a.toJudgeMatches(open, false)})
	return nil
}

func (a *API) judgeClaim(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", errMatchNotFound.Message)
	if err != nil {
		return err
	}
	if err := a.store.ClaimMatch(r.Context(), accountFrom(r).ID, id, a.now()); err != nil {
		return judgeError(err)
	}
	a.hub.Notify(id)
	return a.judgeMatches(w, r)
}

func (a *API) judgeRelease(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", errMatchNotFound.Message)
	if err != nil {
		return err
	}
	if err := a.store.ReleaseMatch(r.Context(), accountFrom(r).ID, id, a.now()); err != nil {
		return judgeError(err)
	}
	a.hub.Notify(id)
	return a.judgeMatches(w, r)
}

func (a *API) judgeSlots(w http.ResponseWriter, r *http.Request) error {
	slots, err := a.store.JudgeSlots(r.Context(), accountFrom(r).ID, a.now())
	if err != nil {
		return err
	}
	writeJSON(w, toSlots(slots))
	return nil
}

func (a *API) judgeCreateSlot(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		StartsAt *string `json:"startsAt"`
		EndsAt   *string `json:"endsAt"`
		Note     *string `json:"note"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	start, err := requestTime(req.StartsAt, "startsAt", "Bitte gib an, ab wann du kannst.")
	if err != nil {
		return err
	}
	end, err := requestTime(req.EndsAt, "endsAt", "Bitte gib an, bis wann du kannst.")
	if err != nil {
		return err
	}
	if !end.After(start) {
		return BadRequest("Das Ende muss nach dem Beginn liegen.").On("endsAt")
	}
	note := optionalText(req.Note)
	if tooLong(note, maxSlotNote) {
		return BadRequest("Die Notiz ist zu lang (höchstens " + strconv.Itoa(maxSlotNote) + " Zeichen).").On("note")
	}
	if err := a.store.CreateJudgeSlot(r.Context(), accountFrom(r).ID, start, end, note, a.now()); err != nil {
		return judgeError(err)
	}
	return a.judgeSlots(w, r)
}

func (a *API) judgeDeleteSlot(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Zeitfenster nicht gefunden.")
	if err != nil {
		return err
	}
	if err := a.store.DeleteJudgeSlot(r.Context(), accountFrom(r).ID, id); err != nil {
		return judgeError(err)
	}
	return a.judgeSlots(w, r)
}

type judgeWarningCategoryJSON struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Level string `json:"level"`
}

type judgeWarningJSON struct {
	ID        int64                    `json:"id"`
	IssuedAt  string                   `json:"issuedAt"`
	MatchID   *int64                   `json:"matchId"`
	Team      teamRefJSON              `json:"team"`
	Player    *teamRefJSON             `json:"player"`
	Category  judgeWarningCategoryJSON `json:"category"`
	Note      string                   `json:"note"`
	RevokedAt *string                  `json:"revokedAt"`
}

func (a *API) judgeWarnings(w http.ResponseWriter, r *http.Request) error {
	list, err := a.store.JudgeWarnings(r.Context(), accountFrom(r).ID)
	if err != nil {
		return err
	}
	out := make([]judgeWarningJSON, len(list))
	for i, wa := range list {
		out[i] = judgeWarningJSON{
			ID: wa.ID, IssuedAt: wa.IssuedAt, MatchID: wa.MatchID, Team: teamRefJSON{wa.Team.Slug, wa.Team.Name},
			Category: judgeWarningCategoryJSON{strconv.FormatInt(wa.CategoryID, 10), wa.CategoryName, wa.Penalty},
			Note:     wa.Note, RevokedAt: wa.RevokedAt,
		}
		if wa.PlayerSlug != nil {
			out[i].Player = &teamRefJSON{*wa.PlayerSlug, deref(wa.PlayerName)}
		}
	}
	writeJSON(w, out)
	return nil
}

type addressJSON struct {
	Name    string `json:"name"`
	Street  string `json:"street"`
	Extra   string `json:"extra"`
	Zip     string `json:"zip"`
	City    string `json:"city"`
	Country string `json:"country"`
}

type kitJSON struct {
	Enabled   bool         `json:"enabled"`
	Address   *addressJSON `json:"address"`
	UpdatedAt *string      `json:"updatedAt"`
	ShippedAt *string      `json:"shippedAt"`
}

var errKitOff = Conflict("Der Versand ist noch nicht eingerichtet.")

// kitContext binds a sealed address to its judge, so a row copied to another
// account doesn't decrypt.
func kitContext(judgeID int64) []byte { return []byte("judge-kit:" + strconv.FormatInt(judgeID, 10)) }

func (a *API) openAddress(judgeID int64, sealed []byte) (*addressJSON, error) {
	plain, err := a.secrets.Open(sealed, kitContext(judgeID))
	if err != nil {
		return nil, err
	}
	var addr addressJSON
	if err := json.Unmarshal(plain, &addr); err != nil {
		return nil, err
	}
	return &addr, nil
}

func (a *API) judgeKit(w http.ResponseWriter, r *http.Request) error {
	id := accountFrom(r).ID
	k, err := a.store.JudgeKit(r.Context(), id)
	if err != nil {
		return err
	}
	out := kitJSON{Enabled: a.secrets != nil, UpdatedAt: k.UpdatedAt, ShippedAt: k.ShippedAt}
	if a.secrets != nil && k.Address != nil {
		if out.Address, err = a.openAddress(id, k.Address); err != nil {
			// A changed key leaves the old address unreadable; the judge enters it again.
			log.Printf("judge %d: kit address: %v", id, err)
		}
	}
	writeJSON(w, out)
	return nil
}

const (
	maxAddressField  = 100
	maxAddressStreet = 200
)

func checkAddress(addr *addressJSON) error {
	fields := []struct {
		v            *string
		field, label string
		required     bool
		limit        int
	}{
		{&addr.Name, "name", "deinen Namen", true, maxAddressField},
		{&addr.Street, "street", "Straße und Hausnummer", true, maxAddressStreet},
		{&addr.Extra, "extra", "", false, maxAddressStreet},
		{&addr.Zip, "zip", "die Postleitzahl", true, maxAddressField},
		{&addr.City, "city", "den Ort", true, maxAddressField},
		{&addr.Country, "country", "", false, maxAddressField},
	}
	for _, f := range fields {
		*f.v = strings.TrimSpace(*f.v)
		if f.required && *f.v == "" {
			return BadRequest("Bitte gib " + f.label + " an.").On(f.field)
		}
		if utf8.RuneCountInString(*f.v) > f.limit {
			return BadRequest("Das ist zu lang (höchstens " + strconv.Itoa(f.limit) + " Zeichen).").On(f.field)
		}
	}
	if addr.Country == "" {
		addr.Country = "Deutschland"
	}
	return nil
}

func (a *API) judgeSaveKit(w http.ResponseWriter, r *http.Request) error {
	if a.secrets == nil {
		return errKitOff
	}
	var addr addressJSON
	if err := decodeBody(r, &addr); err != nil {
		return err
	}
	if err := checkAddress(&addr); err != nil {
		return err
	}
	plain, err := json.Marshal(addr)
	if err != nil {
		return err
	}
	id := accountFrom(r).ID
	if err := a.store.SaveJudgeKit(r.Context(), id, a.secrets.Seal(plain, kitContext(id)), a.now()); err != nil {
		return err
	}
	return a.judgeKit(w, r)
}

func (a *API) judgeDeleteKit(w http.ResponseWriter, r *http.Request) error {
	if err := a.store.DeleteJudgeKit(r.Context(), accountFrom(r).ID); err != nil {
		return err
	}
	return a.judgeKit(w, r)
}
