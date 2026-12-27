package api

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/app"
)

type harvestAPIRunner struct{}

func (harvestAPIRunner) Acquire(context.Context) (func(), error) { return func() {}, nil }
func (harvestAPIRunner) CheckReady(context.Context) error        { return nil }
func (harvestAPIRunner) RunAttempt(context.Context) app.HarvestAttempt {
	return app.HarvestAttempt{Reason: "unexpected input during API test"}
}

func TestHarvestJobAPI(t *testing.T) {
	jobs, err := app.OpenHarvestJobs(filepath.Join(t.TempDir(), "jobs.json"), harvestAPIRunner{})
	if err != nil {
		t.Fatal(err)
	}
	server, err := New(Config{Backend: &apiTestBackend{}, Assets: fstest.MapFS{"index.html": {Data: []byte("ok")}}, HarvestJobs: jobs})
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})
	post := func(path, body string, status int) *http.Response {
		t.Helper()
		res, err := http.DefaultClient.Do(newCommandRequest(t, server, path, body))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = res.Body.Close() })
		if res.StatusCode != status {
			t.Fatalf("%s status = %d, want %d", path, res.StatusCode, status)
		}
		return res
	}
	res := post("/api/v1/jobs", `{"route":"lower-kurast","title":"Klara 100","attempts":100}`, http.StatusCreated)
	var job app.HarvestJob
	if err := json.NewDecoder(res.Body).Decode(&job); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/jobs/" + job.ID
	post(path+"/delete", "{}", http.StatusNoContent)
	post(path+"/delete", "{}", http.StatusConflict)
	res = post("/api/v1/jobs", `{"route":"lower-kurast","title":"Klara 100","attempts":100}`, http.StatusCreated)
	if err := json.NewDecoder(res.Body).Decode(&job); err != nil {
		t.Fatal(err)
	}
	path = "/api/v1/jobs/" + job.ID
	editBody := `{"route":"lower-kurast","title":"Klara 10","attempts":10}`
	post(path+"/edit", editBody, http.StatusOK)
	post(path+"/start", "{}", http.StatusNoContent)
	post(path+"/delete", "{}", http.StatusConflict)
	post(path+"/edit", editBody, http.StatusConflict)
	post(path+"/start", "{}", http.StatusConflict)
	post("/api/v1/session/start", "{}", http.StatusConflict)
	post(path+"/stop", "{}", http.StatusNoContent)
	list, err := http.Get(server.URL() + "/api/v1/jobs")
	if err != nil {
		t.Fatal(err)
	}
	defer list.Body.Close()
	var saved []app.HarvestJob
	if err := json.NewDecoder(list.Body).Decode(&saved); err != nil || len(saved) != 1 || saved[0].Attempts != 10 || saved[0].Title != "Klara 10" ||
		len(saved[0].Results) != 0 {
		t.Fatalf("saved jobs = %+v, error = %v", saved, err)
	}
}
