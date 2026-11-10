//go:build e2e

package main

import (
	"log"
	"os"
	"strconv"
	"time"
)

// The e2e build (`go run -tags e2e .`, web/playwright.config.ts) runs its
// clock E2E_CLOCK_OFFSET_MS off the real one, the same offset the tests use,
// so the fixture league's fixed dates (testdata/demo, around November 2026)
// stay "now" for the tests. It never goes into the image.
func clock() func() time.Time {
	ms, err := strconv.ParseInt(os.Getenv("E2E_CLOCK_OFFSET_MS"), 10, 64)
	if err != nil {
		return nil
	}
	offset := time.Duration(ms) * time.Millisecond
	log.Printf("e2e build: the clock reads %s", time.Now().Add(offset).UTC().Format(time.RFC3339))
	return func() time.Time { return time.Now().Add(offset) }
}
