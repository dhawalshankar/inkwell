package roster

import (
	"fmt"
	"slices"
)

// Permission is a duty a manager hands a deputy (§9: "Stellvertreter kann
// jedes Kadermitglied sein"). The manager has them all.
type Permission string

const (
	PermSchedule Permission = "schedule"
	PermLineup   Permission = "lineup"
	PermResult   Permission = "result"
	PermRoster   Permission = "roster"
)

var Permissions = []Permission{PermSchedule, PermLineup, PermResult, PermRoster}

// ParsePermissions returns the set sorted and without repeats; it may be empty.
func ParsePermissions(in []string) ([]Permission, error) {
	out := []Permission{}
	for _, s := range in {
		p := Permission(s)
		if !slices.Contains(Permissions, p) {
			return nil, fmt.Errorf("%w: %q", ErrUnknownPermission, s)
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out, nil
}

// Actor is an account as it stands towards one team.
type Actor struct {
	Admin, Manager bool
	// Granted to the account as a deputy; it counts only while the deputy
	// is an active player of the team.
	Deputy       []Permission
	DeputyActive bool
}

func (a Actor) Can(p Permission) bool {
	return a.Admin || a.Manager || (a.DeputyActive && slices.Contains(a.Deputy, p))
}

// CanAppointDeputies: deputies stand in for the manager, so only the
// manager (or an admin) names them.
func (a Actor) CanAppointDeputies() bool { return a.Admin || a.Manager }
