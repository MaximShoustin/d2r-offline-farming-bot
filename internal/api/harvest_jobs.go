package api

import (
	"net/http"
	"strings"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/app"
)

// HarvestJobAvailable reports whether the isolated runner can take the desktop input slot.
func (b *LiveBackend) HarvestJobAvailable() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	status := b.status
	return status.D2R.State == "attached" && status.Compatibility.ActualVersion == "3.4.95032" && !status.Compatibility.PrivilegeMismatch &&
		status.Compatibility.GameStateMode == "read_only" && status.PendingIntent == "" &&
		(status.State == string(app.SupervisorStateIdle) || status.State == string(app.SupervisorStateIdleInGame)) &&
		!routeWorkflowBusy(b.routeWorkflow.State)
}

func (s *Server) serializeHarvestWorkflow(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.harvestJobs == nil || !strings.HasPrefix(r.URL.Path, "/api/") ||
			r.Method == http.MethodGet || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		s.workflowMu.Lock()
		defer s.workflowMu.Unlock()
		jobsEndpoint := r.URL.Path == "/api/v1/jobs" || strings.HasPrefix(r.URL.Path, "/api/v1/jobs/")
		if !jobsEndpoint && s.harvestJobs.Active() {
			if r.URL.Path == "/api/v1/session/emergency-stop" {
				if !requireJSONPost(w, r, s, true) {
					return
				}
				for _, job := range s.harvestJobs.List() {
					if s.harvestJobs.Stop(job.ID) {
						break
					}
				}
				var request CommandRequest
				if s.decodeBody(w, r, &request) {
					s.writeJSON(w, http.StatusOK, CommandResponse{SchemaVersion: schemaVersion, CommandID: request.CommandID, State: "idle"})
				}
				return
			}
			s.writeError(w, http.StatusConflict, "harvest_job_active", requestIDFrom(r), nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHarvestJobs(w http.ResponseWriter, r *http.Request) {
	if s.harvestJobs == nil {
		s.writeError(w, http.StatusServiceUnavailable, "harvest_jobs_unavailable", requestIDFrom(r), nil)
		return
	}
	if r.Method == http.MethodGet {
		s.writeJSON(w, http.StatusOK, s.harvestJobs.List())
		return
	}
	if !requireJSONPost(w, r, s, true) {
		return
	}
	var body struct {
		Route    string `json:"route"`
		Title    string `json:"title"`
		Attempts int    `json:"attempts"`
	}
	if !s.decodeBody(w, r, &body) {
		return
	}
	job, err := s.harvestJobs.Add(body.Route, body.Title, body.Attempts)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "harvest_job_create_failed", requestIDFrom(r), map[string]any{"reason": err.Error()})
		return
	}
	s.writeJSON(w, http.StatusCreated, job)
}

func (s *Server) handleHarvestRunePreferences(w http.ResponseWriter, r *http.Request) {
	if s.harvestJobs == nil {
		s.writeError(w, http.StatusServiceUnavailable, "harvest_jobs_unavailable", requestIDFrom(r), nil)
		return
	}
	list, save := s.harvestJobs.RunePreferences, s.harvestJobs.SetRunePreference
	if r.URL.Path == "/api/v1/jobs/loot" {
		list, save = s.harvestJobs.LootPreferences, s.harvestJobs.SetLootPreference
	}
	if r.Method == http.MethodGet {
		preferences, err := list()
		if err != nil {
			s.logger.Error("Read harvest rune choices", "error", err)
			s.writeError(w, http.StatusInternalServerError, "harvest_rune_choices_unavailable", requestIDFrom(r), nil)
			return
		}
		s.writeJSON(w, http.StatusOK, preferences)
		return
	}
	if !requireJSONPost(w, r, s, true) {
		return
	}
	var body struct {
		Code    string `json:"code"`
		Collect *bool  `json:"collect"`
	}
	if !s.decodeBody(w, r, &body) {
		return
	}
	if body.Collect == nil {
		s.writeError(w, http.StatusBadRequest, "request_invalid", requestIDFrom(r), nil)
		return
	}
	if err := save(body.Code, *body.Collect); err != nil {
		s.writeError(w, http.StatusBadRequest, "harvest_rune_choice_failed", requestIDFrom(r), map[string]any{"reason": err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleHarvestJobAction(w http.ResponseWriter, r *http.Request) {
	if !requireJSONPost(w, r, s, true) {
		return
	}
	if s.harvestJobs == nil {
		s.writeError(w, http.StatusServiceUnavailable, "harvest_jobs_unavailable", requestIDFrom(r), nil)
		return
	}
	switch r.PathValue("action") {
	case "delete":
		if err := s.harvestJobs.Delete(r.PathValue("jobID")); err != nil {
			s.writeError(w, http.StatusConflict, "harvest_job_delete_failed", requestIDFrom(r), map[string]any{"reason": err.Error()})
			return
		}
	case "edit":
		var body struct {
			Route    string `json:"route"`
			Title    string `json:"title"`
			Attempts int    `json:"attempts"`
		}
		if !s.decodeBody(w, r, &body) {
			return
		}
		job, err := s.harvestJobs.Edit(r.PathValue("jobID"), body.Route, body.Title, body.Attempts)
		if err != nil {
			s.writeError(w, http.StatusConflict, "harvest_job_edit_failed", requestIDFrom(r), map[string]any{"reason": err.Error()})
			return
		}
		s.writeJSON(w, http.StatusOK, job)
		return
	case "start":
		if err := s.harvestJobs.Start(r.PathValue("jobID")); err != nil {
			s.writeError(w, http.StatusConflict, "harvest_job_start_failed", requestIDFrom(r), map[string]any{"reason": err.Error()})
			return
		}
	case "stop":
		if !s.harvestJobs.Stop(r.PathValue("jobID")) {
			s.writeError(w, http.StatusConflict, "harvest_job_inactive", requestIDFrom(r), nil)
			return
		}
	default:
		s.writeError(w, http.StatusNotFound, "request_invalid", requestIDFrom(r), nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
