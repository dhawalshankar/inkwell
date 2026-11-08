package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"inkwell/internal/store"
)

// The shipping address for the kit the league sends judges and streamers: the
// caller's own on /api/judge/kit and /api/streamer/kit, revealed to admins on
// their judge and streamer pages.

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

var (
	errKitOff = Conflict("Der Versand ist noch nicht eingerichtet.")
	errNoKit  = NotFound("Es ist keine Versandadresse hinterlegt.")
)

// kitContext binds a sealed address to its account, so a row copied to
// another account doesn't decrypt. The prefix predates streamers; changing it
// would make the stored addresses unreadable.
func kitContext(accountID int64) []byte {
	return []byte("judge-kit:" + strconv.FormatInt(accountID, 10))
}

func (a *API) openAddress(accountID int64, sealed []byte) (*addressJSON, error) {
	plain, err := a.secrets.Open(sealed, kitContext(accountID))
	if err != nil {
		return nil, err
	}
	var addr addressJSON
	if err := json.Unmarshal(plain, &addr); err != nil {
		return nil, err
	}
	return &addr, nil
}

func (a *API) kit(w http.ResponseWriter, r *http.Request) error {
	id := accountFrom(r).ID
	k, err := a.store.Kit(r.Context(), id)
	if err != nil {
		return err
	}
	out := kitJSON{Enabled: a.secrets != nil, UpdatedAt: k.UpdatedAt, ShippedAt: k.ShippedAt}
	if a.secrets != nil && k.Address != nil {
		if out.Address, err = a.openAddress(id, k.Address); err != nil {
			// A changed key leaves the old address unreadable; its owner enters it again.
			log.Printf("account %d: kit address: %v", id, err)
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

func (a *API) saveKit(w http.ResponseWriter, r *http.Request) error {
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
	if err := a.store.SaveKit(r.Context(), id, a.secrets.Seal(plain, kitContext(id)), a.now()); err != nil {
		return err
	}
	return a.kit(w, r)
}

func (a *API) deleteKit(w http.ResponseWriter, r *http.Request) error {
	if err := a.store.DeleteKit(r.Context(), accountFrom(r).ID); err != nil {
		return err
	}
	return a.kit(w, r)
}

// revealKit answers an admin with the address of accountID, which must have role.
func (a *API) revealKit(w http.ResponseWriter, r *http.Request, accountID int64, role string) error {
	if a.secrets == nil {
		return errKitOff
	}
	sealed, err := a.store.RevealKit(r.Context(), accountID, role, &accountFrom(r).ID)
	if err != nil {
		return err
	}
	addr, err := a.openAddress(accountID, sealed)
	if err != nil {
		return Conflict("Die Adresse lässt sich mit dem jetzigen Schlüssel nicht entschlüsseln. Sie muss neu eingegeben werden.")
	}
	writeJSON(w, struct {
		Address *addressJSON `json:"address"`
	}{addr})
	return nil
}

func kitError(err error, notFound *Error) error {
	switch {
	case errors.Is(err, store.ErrNoAccount):
		return notFound
	case errors.Is(err, store.ErrNoKit):
		return errNoKit
	}
	return err
}
