//go:build !e2e

package main

import "time"

// clock is the server's time. Only the e2e build (clock_e2e.go) moves it.
func clock() func() time.Time { return nil }
