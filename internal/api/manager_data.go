package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"inkwell/internal/store"
)

// A team's shipping and billing address (/manager/versand) and the export of
// what is stored about the account and the team (DSGVO Art. 15). Admins read
// the addresses on /admin/teams, each look audited.

func (a *API) routeManagerData(manager func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/manager/team/{slug}/addresses", manager(a.managerAddresses))
	a.mux.Handle("POST /api/manager/team/{slug}/addresses/{kind}", manager(a.mutation(a.managerSaveAddress)))
	a.mux.Handle("POST /api/manager/team/{slug}/addresses/{kind}/delete", manager(a.mutation(a.managerDeleteAddress)))
	a.mux.Handle("GET /api/manager/team/{slug}/export", manager(a.managerExport))
}

type teamAddressJSON struct {
	Address   *addressJSON `json:"address"`
	UpdatedAt *string      `json:"updatedAt"`
}

type teamAddressesJSON struct {
	Enabled  bool            `json:"enabled"`
	Shipping teamAddressJSON `json:"shipping"`
	Billing  teamAddressJSON `json:"billing"`
}

var errNoTeamAddress = NotFound("Diese Adresse ist nicht hinterlegt.")

// teamAddressContext binds a sealed address to its team and kind.
func teamAddressContext(teamID int64, kind string) []byte {
	return []byte("team-address:" + strconv.FormatInt(teamID, 10) + ":" + kind)
}

// openTeamAddresses decrypts what can be decrypted; an address sealed with
// another key stays empty, for its team to enter again.
func (a *API) openTeamAddresses(teamID int64, list []store.TeamAddress) teamAddressesJSON {
	out := teamAddressesJSON{Enabled: a.secrets != nil}
	if a.secrets == nil {
		return out
	}
	for _, ta := range list {
		plain, err := a.secrets.Open(ta.Address, teamAddressContext(teamID, ta.Kind))
		var addr addressJSON
		if err == nil {
			err = json.Unmarshal(plain, &addr)
		}
		if err != nil {
			log.Printf("team %d: %s address: %v", teamID, ta.Kind, err)
			continue
		}
		entry := teamAddressJSON{&addr, &ta.UpdatedAt}
		if ta.Kind == "billing" {
			out.Billing = entry
		} else {
			out.Shipping = entry
		}
	}
	return out
}

func (a *API) writeTeamAddresses(w http.ResponseWriter, r *http.Request, teamID int64) error {
	list, err := a.store.TeamAddresses(r.Context(), teamID)
	if err != nil {
		return err
	}
	writeJSON(w, a.openTeamAddresses(teamID, list))
	return nil
}

func (a *API) managerAddresses(w http.ResponseWriter, r *http.Request) error {
	id, err := a.managedTeam(r)
	if err != nil {
		return err
	}
	return a.writeTeamAddresses(w, r, id)
}

func teamAddressError(err error) error {
	switch {
	case errors.Is(err, store.ErrAddressKind), errors.Is(err, store.ErrNoAddress):
		return errNoTeamAddress
	case errors.Is(err, store.ErrNoTeam):
		return errTeamNotFound
	}
	return err
}

func (a *API) managerSaveAddress(w http.ResponseWriter, r *http.Request) error {
	id, err := a.managedTeam(r)
	if err != nil {
		return err
	}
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
	kind := r.PathValue("kind")
	if err := a.store.SaveTeamAddress(r.Context(), id, kind, a.secrets.Seal(plain, teamAddressContext(id, kind)), &accountFrom(r).ID, a.now()); err != nil {
		return teamAddressError(err)
	}
	return a.writeTeamAddresses(w, r, id)
}

func (a *API) managerDeleteAddress(w http.ResponseWriter, r *http.Request) error {
	id, err := a.managedTeam(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteTeamAddress(r.Context(), id, r.PathValue("kind"), &accountFrom(r).ID); err != nil {
		return teamAddressError(err)
	}
	return a.writeTeamAddresses(w, r, id)
}

type exportJSON struct {
	ExportedAt string `json:"exportedAt"`
	Note       string `json:"note"`
	// Sections by name, each the stored rows.
	Data      map[string][]map[string]any `json:"data"`
	Addresses teamAddressesJSON           `json:"addresses"`
}

const exportNote = "Auskunft nach Art. 15 DSGVO: alles, was Inkwell zu deinem Konto und zu diesem Team an personenbezogenen Daten speichert. " +
	"Passwörter und Sitzungsschlüssel sind nur als Hash gespeichert und nicht enthalten. Fotos und das Logo sind auf den öffentlichen Seiten abrufbar."

// inlineJSON turns the columns stored as JSON text into JSON for the file.
func inlineJSON(sections map[string][]map[string]any) {
	for _, key := range [][2]string{{"surveyAnswers", "answers"}, {"activity", "detail"}, {"deputyGrants", "permissions"},
		{"judgeTests", "questions"}, {"judgeTests", "answers"}} {
		for _, rec := range sections[key[0]] {
			if s, ok := rec[key[1]].(string); ok && json.Valid([]byte(s)) {
				rec[key[1]] = json.RawMessage(s)
			}
		}
	}
}

// managerExport is the data export as a JSON file to download.
func (a *API) managerExport(w http.ResponseWriter, r *http.Request) error {
	id, err := a.managedTeam(r)
	if err != nil {
		return err
	}
	d, err := a.store.ExportTeamData(r.Context(), accountFrom(r).ID, id)
	if err != nil {
		return teamAddressError(err)
	}
	inlineJSON(d.Sections)
	now := a.now()
	w.Header().Set("Content-Disposition", `attachment; filename="inkwell-datenauskunft-`+r.PathValue("slug")+"-"+now.UTC().Format(time.DateOnly)+`.json"`)
	writeJSON(w, exportJSON{ExportedAt: utc(now), Note: exportNote, Data: d.Sections, Addresses: a.openTeamAddresses(id, d.Addresses)})
	return nil
}

type accountExportJSON struct {
	ExportedAt string                      `json:"exportedAt"`
	Note       string                      `json:"note"`
	Data       map[string][]map[string]any `json:"data"`
	KitAddress *addressJSON                `json:"kitAddress"`
}

const accountExportNote = "Auskunft nach Art. 15 DSGVO: was Inkwell zu deinem Konto speichert. " +
	"Passwörter, Sitzungsschlüssel und Zugangsschlüssel sind nicht enthalten. " +
	"Die Daten eines Teams, das du betreust, lädst du im Teambereich unter „Versand“ herunter. " +
	"Für Nachrichten über das Kontaktformular, Gewinnspiele und Spielerdaten wende dich an die Ligaleitung."

// accountExport is the data export of the logged-in account, whatever its roles.
func (a *API) accountExport(w http.ResponseWriter, r *http.Request) error {
	id := accountFrom(r).ID
	d, err := a.store.ExportAccountData(r.Context(), id)
	if err != nil {
		return err
	}
	inlineJSON(d.Sections)
	now := a.now()
	out := accountExportJSON{ExportedAt: utc(now), Note: accountExportNote, Data: d.Sections}
	if a.secrets != nil && d.KitAddress != nil {
		if out.KitAddress, err = a.openAddress(id, d.KitAddress); err != nil {
			log.Printf("account %d: kit address: %v", id, err)
		}
	}
	w.Header().Set("Content-Disposition", `attachment; filename="inkwell-datenauskunft-`+now.UTC().Format(time.DateOnly)+`.json"`)
	writeJSON(w, out)
	return nil
}

// adminTeamAddresses reveals a team's addresses to an admin, for sending
// prizes and writing the invoice.
func (a *API) adminTeamAddresses(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", errTeamNotFound.Message)
	if err != nil {
		return err
	}
	if a.secrets == nil {
		return errKitOff
	}
	list, err := a.store.RevealTeamAddresses(r.Context(), id, &accountFrom(r).ID)
	if err != nil {
		return teamAddressError(err)
	}
	writeJSON(w, a.openTeamAddresses(id, list))
	return nil
}
