// Package cards syncs the card catalogue from Lorcast (https://lorcast.com) and
// serves cached card images, so visitors never load anything from a third party.
package cards

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"inkwell/internal/store"
)

// Source fetches Lorcast API paths such as "sets" or "sets/1/cards".
type Source interface {
	Fetch(ctx context.Context, path string) ([]byte, error)
}

// HTTPSource is the Lorcast API. Lorcast asks for 50-100 ms between requests;
// Sync waits Delay between them.
type HTTPSource struct {
	Base      string // e.g. "https://api.lorcast.com/v0"
	UserAgent string
	Client    *http.Client
	Delay     time.Duration
}

const maxResponse = 8 << 20

func (h HTTPSource) Fetch(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(h.Base, "/")+"/"+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", h.UserAgent)
	client := h.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", req.URL, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err == nil && len(body) > maxResponse {
		err = fmt.Errorf("GET %s: response over %d bytes", req.URL, maxResponse)
	}
	return body, err
}

// DirSource reads a saved copy of the API: "sets" from sets.json, "sets/1/cards"
// from sets/1/cards.json. testdata/lorcast is one, for tests and offline development.
type DirSource string

func (d DirSource) Fetch(_ context.Context, path string) ([]byte, error) {
	return os.ReadFile(filepath.Join(string(d), filepath.FromSlash(path)+".json"))
}

// NewSource is a DirSource for a directory, else the Lorcast API at that base URL.
func NewSource(where, userAgent string) Source {
	if info, err := os.Stat(where); err == nil && info.IsDir() {
		return DirSource(where)
	}
	return HTTPSource{Base: where, UserAgent: userAgent, Delay: 200 * time.Millisecond}
}

type lorcastSet struct {
	ID         string  `json:"id"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	ReleasedAt *string `json:"released_at"`
}

type lorcastCard struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Version    *string  `json:"version"`
	ReleasedAt *string  `json:"released_at"`
	Cost       int      `json:"cost"`
	Inkwell    bool     `json:"inkwell"`
	Ink        *string  `json:"ink"`
	Inks       []string `json:"inks"`
	Type       []string `json:"type"`
	Rarity     string   `json:"rarity"`
	Number     string   `json:"collector_number"`
	Legalities struct {
		Core *string `json:"core"`
	} `json:"legalities"`
	Set       struct{ Code string } `json:"set"`
	ImageURIs struct {
		Digital struct{ Small, Normal, Large string }
	} `json:"image_uris"`
}

// ImageHost is where card images may be fetched from.
const ImageHost = "cards.lorcast.io"

func (c lorcastCard) imageURL() *string {
	d := c.ImageURIs.Digital
	for _, u := range []string{d.Normal, d.Large, d.Small} {
		if p, err := url.Parse(u); err == nil && p.Scheme == "https" && p.Host == ImageHost {
			return &u
		}
	}
	return nil
}

// ink is the combo id of the card's inks: a dual-ink card has no ink but two inks.
func (c lorcastCard) ink() *string {
	inks := c.Inks
	if len(inks) < 2 && c.Ink != nil {
		inks = []string{*c.Ink}
	}
	if len(inks) == 0 {
		return nil
	}
	ids := make([]string, len(inks))
	for i, ink := range inks {
		ids[i] = strings.ToLower(ink)
	}
	slices.Sort(ids)
	combo := strings.Join(slices.Compact(ids), "_")
	return &combo
}

func fetchJSON(ctx context.Context, src Source, path string, v any) error {
	body, err := src.Fetch(ctx, path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

type Result struct {
	Sets, Cards int
	// Cards whose image changed, so their cached copy is outdated.
	ChangedImages []string
}

// Sync reads every set and its cards and saves them in one transaction, so a
// failed request leaves the previous catalogue as it was.
func Sync(ctx context.Context, st *store.Store, src Source) (Result, error) {
	var sets struct{ Results []lorcastSet }
	if err := fetchJSON(ctx, src, "sets", &sets); err != nil {
		return Result{}, err
	}
	if len(sets.Results) == 0 {
		return Result{}, fmt.Errorf("lorcast lists no sets")
	}
	var delay time.Duration
	if h, ok := src.(HTTPSource); ok {
		delay = h.Delay
	}
	var saveSets []store.Set
	var saveCards []store.Card
	for _, s := range sets.Results {
		if s.Code == "" || strings.ContainsAny(s.Code, "/?#") {
			return Result{}, fmt.Errorf("lorcast set %q has an unusable code", s.ID)
		}
		saveSets = append(saveSets, store.Set{Code: s.Code, LorcastID: s.ID, Name: s.Name, ReleasedAt: s.ReleasedAt})
		select {
		case <-ctx.Done():
			return Result{}, ctx.Err()
		case <-time.After(delay):
		}
		var cards []lorcastCard
		if err := fetchJSON(ctx, src, "sets/"+url.PathEscape(s.Code)+"/cards", &cards); err != nil {
			return Result{}, err
		}
		for _, c := range cards {
			if c.ID == "" || c.Name == "" || len(c.Type) == 0 {
				continue
			}
			saveCards = append(saveCards, store.Card{
				ID: c.ID, SetCode: s.Code, CollectorNumber: c.Number, Name: c.Name, Version: c.Version,
				Cost: c.Cost, Ink: c.ink(), Inkable: c.Inkwell, Types: c.Type, Rarity: c.Rarity,
				CoreLegality: c.Legalities.Core, ImageURL: c.imageURL(), ReleasedAt: c.ReleasedAt,
			})
		}
	}
	changed, err := st.SaveCards(ctx, saveSets, saveCards, time.Now())
	if err != nil {
		return Result{}, err
	}
	return Result{Sets: len(saveSets), Cards: len(saveCards), ChangedImages: changed}, nil
}

// Keep syncs once the last sync is a day old, checking hourly, until ctx ends.
// A failed sync is logged and retried at the next check.
func Keep(ctx context.Context, st *store.Store, src Source, images *Images) {
	check := func() {
		last, err := st.CardsSyncedAt(ctx)
		if err != nil {
			log.Printf("cards: %v", err)
			return
		}
		if time.Since(last) < 24*time.Hour {
			return
		}
		res, err := Sync(ctx, st, src)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("cards: sync failed, retrying in an hour: %v", err)
			}
			return
		}
		if images != nil {
			images.Forget(res.ChangedImages)
		}
		log.Printf("cards: synced %d cards in %d sets", res.Cards, res.Sets)
	}
	check()
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			check()
		}
	}
}
