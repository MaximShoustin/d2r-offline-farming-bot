package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

type harvestJobTestRunner struct {
	ready error
	run   func(context.Context) HarvestAttempt
}

func (r harvestJobTestRunner) Acquire(context.Context) (func(), error) { return func() {}, nil }
func (r harvestJobTestRunner) CheckReady(context.Context) error        { return r.ready }
func (r harvestJobTestRunner) RunAttempt(ctx context.Context) HarvestAttempt {
	return r.run(ctx)
}

func TestHarvestJobPersistsRecoveredAttempts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	attempts := 0
	runner := harvestJobTestRunner{run: func(ctx context.Context) HarvestAttempt {
		if collectHarvestItem(ctx, "r01") || !collectHarvestItem(ctx, "r29") {
			t.Error("attempt did not receive the saved rune choices")
		}
		if collectHarvestItem(ctx, "cm3") || !collectHarvestItem(ctx, "cm1") {
			t.Error("attempt did not receive the saved charm choices")
		}
		attempts++
		if attempts == 1 {
			return HarvestAttempt{Chests: 2, Reason: "Teleport failed", Recovered: true}
		}
		rings, smallCharms, grandCharms := 1, 2, 0
		return HarvestAttempt{Chests: 6, Runes: []string{"Sur Rune"}, Deposits: []string{"Sur Rune"}, Rings: &rings,
			SmallCharmsFound: &smallCharms, GrandCharmsFound: &grandCharms}
	}}
	store, err := OpenHarvestJobs(path, runner)
	if err != nil {
		t.Fatal(err)
	}
	store.countdown = 0
	if err := store.SetRunePreference("r01", false); err != nil {
		t.Fatal(err)
	}
	if err := store.SetLootPreference("cm3", false); err != nil {
		t.Fatal(err)
	}
	job, err := store.Add("lower-kurast", "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Start(job.ID); err != nil {
		t.Fatal(err)
	}
	finished := waitHarvestJobIdle(t, store)
	if finished.State != "completed" || len(finished.Results) != 2 ||
		!finished.Results[0].Recovered || len(finished.Results[1].Deposits) != 1 {
		t.Fatalf("unexpected batch result: %+v", finished)
	}
	reloaded, err := OpenHarvestJobs(path, runner)
	if err != nil {
		t.Fatal(err)
	}
	if jobs := reloaded.List(); len(jobs) != 1 || jobs[0].Title != "Lower Kurast" || len(jobs[0].Results) != 2 {
		t.Fatalf("unexpected saved jobs: %+v", jobs)
	}
	if rings := reloaded.List()[0].Results[1].Rings; rings == nil || *rings != 1 {
		t.Fatalf("rare-ring count was not persisted: %v", rings)
	}
	charms := reloaded.List()[0].Results[1]
	if charms.SmallCharmsFound == nil || *charms.SmallCharmsFound != 2 ||
		charms.GrandCharmsFound == nil || *charms.GrandCharmsFound != 0 {
		t.Fatalf("charm counts were not persisted: %+v", charms)
	}
	reloaded.countdown = 0
	if err := reloaded.Start(job.ID); err != nil {
		t.Fatal(err)
	}
	waitHarvestJobIdle(t, reloaded)
	jobs := reloaded.List()
	if len(jobs) != 2 || jobs[0].ID != job.ID || jobs[0].Archived || len(jobs[0].Results) != 2 ||
		!jobs[1].Archived || len(jobs[1].Results) != 2 || jobs[1].Results[0].Reason != "Teleport failed" {
		t.Fatalf("rerun did not preserve prior results: %+v", jobs)
	}
	if _, err := reloaded.Edit(job.ID, "lower-kurast", "Next batch", 10); err != nil {
		t.Fatal(err)
	}
	jobs = reloaded.List()
	if len(jobs) != 3 || jobs[0].Title != "Next batch" || jobs[0].Attempts != 10 ||
		!jobs[2].Archived || jobs[2].Title != "Lower Kurast" || jobs[2].Attempts != 2 {
		t.Fatalf("edit changed prior execution: %+v", jobs)
	}
	if err := reloaded.Start(job.ID); err != nil {
		t.Fatal(err)
	}
	waitHarvestJobIdle(t, reloaded)
	if err := reloaded.Delete(job.ID); err != nil {
		t.Fatal(err)
	}
	reloaded, err = OpenHarvestJobs(path, runner)
	if err != nil {
		t.Fatal(err)
	}
	jobs = reloaded.List()
	if len(jobs) != 3 || !jobs[0].Archived || jobs[0].Title != "Next batch" || len(jobs[0].Results) != 10 {
		t.Fatalf("delete did not preserve the completed execution: %+v", jobs)
	}
}

func TestHarvestJobUnreadyAndCountdownCancel(t *testing.T) {
	runner := harvestJobTestRunner{ready: errors.New("Focus D2R."), run: func(context.Context) HarvestAttempt {
		t.Error("unready or canceled job tried to run")
		return HarvestAttempt{}
	}}
	store, err := OpenHarvestJobs(filepath.Join(t.TempDir(), "jobs.json"), runner)
	if err != nil {
		t.Fatal(err)
	}
	job, err := store.Add("lower-kurast", "100 runs", 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Start(job.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.Start(job.ID); err == nil || !store.Stop(job.ID) {
		t.Fatal("countdown must own the slot and be cancellable")
	}
	if got := waitHarvestJobIdle(t, store); got.State != "ready" || len(got.Results) != 0 {
		t.Fatalf("unexpected canceled job: %+v", got)
	}
	store.countdown = 0
	if err := store.Start(job.ID); err != nil {
		t.Fatal(err)
	}
	if got := waitHarvestJobIdle(t, store); got.State != "ready" || got.Reason != "Focus D2R." || len(got.Results) != 0 {
		t.Fatalf("unexpected failed preflight: %+v", got)
	}
}

func waitHarvestJobIdle(t *testing.T, store *HarvestJobs) HarvestJob {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for store.Active() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if store.Active() {
		t.Fatal("job did not release input ownership")
	}
	return store.List()[0]
}
