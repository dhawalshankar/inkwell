package api

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"inkwell/internal/jobs"
)

type adminJobsResp struct {
	Jobs []struct {
		Name    string `json:"name"`
		Every   *int64 `json:"every"`
		Nightly bool   `json:"nightly"`
		Running bool   `json:"running"`
		Runs    []struct {
			StartedAt   string  `json:"startedAt"`
			FinishedAt  *string `json:"finishedAt"`
			Status      string  `json:"status"`
			Error       *string `json:"error"`
			Detail      *string `json:"detail"`
			TriggeredBy *string `json:"triggeredBy"`
		} `json:"runs"`
	} `json:"jobs"`
}

func TestAdminJobs(t *testing.T) {
	a, s := newTestAPI(t)
	_, admin := loggedIn(t, s, "admin@example.org", "admin")
	_, manager := loggedIn(t, s, "manager@example.org", "manager")
	release := make(chan struct{})
	sched := jobs.NewScheduler(s,
		jobs.Job{Name: "backup", Nightly: true, Run: func(context.Context, time.Time) (string, error) { return "", errors.New("Platte voll") }},
		jobs.Job{Name: "slow", Every: time.Minute, Run: func(context.Context, time.Time) (string, error) {
			<-release
			return "fertig", nil
		}},
	)
	a.WithJobs(sched)
	who := cookieOf(admin)

	wantStatus(t, get(t, a, "/api/admin/jobs", cookieOf(manager)...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/admin/jobs/backup/run", `{}`, cookieOf(manager)...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/admin/jobs/nope/run", `{}`, who...), http.StatusNotFound, "not_found")

	got := decode[adminJobsResp](t, get(t, a, "/api/admin/jobs", who...).Body.Bytes())
	if len(got.Jobs) != 2 || got.Jobs[0].Name != "backup" || !got.Jobs[0].Nightly || got.Jobs[0].Every != nil ||
		got.Jobs[1].Every == nil || *got.Jobs[1].Every != 60 || len(got.Jobs[0].Runs) != 0 {
		t.Fatalf("jobs %+v", got)
	}

	wantStatus(t, post(t, a, "/api/admin/jobs/backup/run", `{}`, who...), http.StatusOK, "")
	sched.Wait()
	if e := hasAudit(t, s, "job.run"); e == nil || e.Target == nil || *e.Target != "backup" {
		t.Fatalf("audit %+v", e)
	}
	got = decode[adminJobsResp](t, get(t, a, "/api/admin/jobs", who...).Body.Bytes())
	run := got.Jobs[0].Runs
	if len(run) != 1 || run[0].Status != "error" || run[0].Error == nil || *run[0].Error != "Platte voll" ||
		run[0].TriggeredBy == nil || *run[0].TriggeredBy != "Name admin@example.org" {
		t.Fatalf("backup runs %+v", run)
	}

	rec := post(t, a, "/api/admin/jobs/slow/run", `{}`, who...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[adminJobsResp](t, rec.Body.Bytes()); !got.Jobs[1].Running {
		t.Fatalf("slow isn't running: %+v", got.Jobs[1])
	}
	wantStatus(t, post(t, a, "/api/admin/jobs/slow/run", `{}`, who...), http.StatusConflict, "conflict")
	close(release)
	sched.Wait()
}

func TestAdminJobsWithoutScheduler(t *testing.T) {
	a, s := newTestAPI(t)
	_, admin := loggedIn(t, s, "admin@example.org", "admin")
	got := decode[adminJobsResp](t, get(t, a, "/api/admin/jobs", cookieOf(admin)...).Body.Bytes())
	if got.Jobs == nil || len(got.Jobs) != 0 {
		t.Fatalf("jobs %+v", got)
	}
	wantStatus(t, post(t, a, "/api/admin/jobs/backup/run", `{}`, cookieOf(admin)...), http.StatusNotFound, "not_found")
}
