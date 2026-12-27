package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// HarvestJob is a saved Lower Kurast batch and its recorded attempts.
type HarvestJob struct {
	ID         string           `json:"id"`
	Title      string           `json:"title"`
	Route      string           `json:"route"`
	Attempts   int              `json:"attempts"`
	State      string           `json:"state"`
	Deadline   *time.Time       `json:"countdown_deadline,omitempty"`
	StartedAt  *time.Time       `json:"started_at,omitempty"`
	FinishedAt *time.Time       `json:"finished_at,omitempty"`
	Reason     string           `json:"reason,omitempty"`
	Results    []HarvestAttempt `json:"results"`
	Archived   bool             `json:"archived,omitempty"`
}

// HarvestAttempt records the observed outcome of one Lower Kurast attempt.
type HarvestAttempt struct {
	Number           int      `json:"number"`
	Seconds          float64  `json:"seconds"`
	Chests           int      `json:"chests"`
	Keys             int      `json:"keys"`
	Rings            *int     `json:"rings,omitempty"`
	Amulets          *int     `json:"amulets,omitempty"`
	SmallCharmsFound *int     `json:"small_charms_found,omitempty"`
	GrandCharmsFound *int     `json:"grand_charms_found,omitempty"`
	Runes            []string `json:"runes"`
	Deposits         []string `json:"deposits"`
	Reason           string   `json:"reason,omitempty"`
	Recovered        bool     `json:"recovered"`
}

// HarvestJobRunner validates and leases the input workflow, then runs one attempt at a time.
type HarvestJobRunner interface {
	Acquire(context.Context) (release func(), err error)
	CheckReady(context.Context) error
	RunAttempt(context.Context) HarvestAttempt
}

// HarvestJobs serializes desktop harvest jobs and persists their progress.
type HarvestJobs struct {
	mu        sync.Mutex
	path      string
	runner    HarvestJobRunner
	jobs      []HarvestJob
	active    string
	cancel    context.CancelFunc
	done      chan struct{}
	closed    bool
	countdown time.Duration
}

// OpenHarvestJobs reads saved jobs and marks abandoned executions as interrupted.
func OpenHarvestJobs(path string, runner HarvestJobRunner) (*HarvestJobs, error) {
	if runner == nil {
		return nil, errors.New("harvest job runner is required")
	}
	store := &HarvestJobs{path: path, runner: runner, countdown: 5 * time.Second}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read harvest jobs: %w", err)
	}
	if err := json.Unmarshal(data, &store.jobs); err != nil {
		return nil, fmt.Errorf("decode harvest jobs: %w", err)
	}
	changed := false
	for i := range store.jobs {
		job := &store.jobs[i]
		switch job.State {
		case "countdown":
			job.State, job.Deadline = "ready", nil
			changed = true
		case "running":
			now := time.Now()
			job.State, job.Reason, job.FinishedAt = "interrupted", "The desktop closed during this job.", &now
			changed = true
		}
	}
	if changed {
		if err := store.save(); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func (s *HarvestJobs) save() error {
	data, err := json.MarshalIndent(s.jobs, "", "  ")
	if err != nil {
		return fmt.Errorf("encode harvest jobs: %w", err)
	}
	if err := writeAtomicYAML(s.path, data, "harvest-jobs"); err != nil {
		return fmt.Errorf("save harvest jobs: %w", err)
	}
	return nil
}

// List returns job snapshots that callers may read independently of the worker.
func (s *HarvestJobs) List() []HarvestJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	jobs := append([]HarvestJob{}, s.jobs...)
	for i := range jobs {
		job := &jobs[i]
		for _, field := range []**time.Time{&job.Deadline, &job.StartedAt, &job.FinishedAt} {
			if *field != nil {
				value := **field
				*field = &value
			}
		}
		job.Results = slices.Clone(job.Results)
		for k := range job.Results {
			if job.Results[k].Rings != nil {
				count := *job.Results[k].Rings
				job.Results[k].Rings = &count
			}
			if job.Results[k].Amulets != nil {
				count := *job.Results[k].Amulets
				job.Results[k].Amulets = &count
			}
			job.Results[k].Runes = slices.Clone(job.Results[k].Runes)
			job.Results[k].Deposits = slices.Clone(job.Results[k].Deposits)
		}
	}
	return jobs
}

// Add saves a ready job without taking input ownership.
func (s *HarvestJobs) Add(route, title string, attempts int) (HarvestJob, error) {
	if route != "lower-kurast" || attempts < 1 {
		return HarvestJob{}, errors.New("Choose Lower Kurast and enter a positive attempt count.")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Lower Kurast"
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return HarvestJob{}, fmt.Errorf("generate harvest job ID: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return HarvestJob{}, errors.New("The desktop is closing.")
	}
	job := HarvestJob{ID: hex.EncodeToString(id[:]), Title: title, Route: route, Attempts: attempts, State: "ready", Results: []HarvestAttempt{}}
	s.jobs = append(s.jobs, job)
	if err := s.save(); err != nil {
		s.jobs = s.jobs[:len(s.jobs)-1]
		return HarvestJob{}, err
	}
	return job, nil
}

// Edit updates an idle job while preserving its ID and prior execution.
func (s *HarvestJobs) Edit(id, route, title string, attempts int) (HarvestJob, error) {
	if route != "lower-kurast" || attempts < 1 {
		return HarvestJob{}, errors.New("Choose Lower Kurast and enter a positive attempt count.")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Lower Kurast"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.editableJobIndex(id)
	if s.closed || index < 0 {
		return HarvestJob{}, errors.New("Only idle jobs can be edited.")
	}
	old := s.jobs[index]
	originalLength := len(s.jobs)
	if err := s.archiveHarvestExecution(index); err != nil {
		return HarvestJob{}, err
	}
	s.jobs[index].State = "ready"
	s.jobs[index].Title, s.jobs[index].Attempts, s.jobs[index].Reason = title, attempts, ""
	s.jobs[index].StartedAt, s.jobs[index].FinishedAt, s.jobs[index].Results = nil, nil, []HarvestAttempt{}
	if err := s.save(); err != nil {
		s.jobs[index] = old
		s.jobs = s.jobs[:originalLength]
		return HarvestJob{}, err
	}
	return s.jobs[index], nil
}

// Delete removes an idle job from the Dashboard and preserves any execution in History.
func (s *HarvestJobs) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// The running batch uses a slice index that deletion could shift.
	if s.closed || s.active != "" {
		return errors.New("Wait for the active job to stop before deleting a job.")
	}
	index := s.editableJobIndex(id)
	if index < 0 {
		return errors.New("This job is unavailable.")
	}
	previous := slices.Clone(s.jobs)
	job := &s.jobs[index]
	if job.FinishedAt != nil || len(job.Results) != 0 {
		job.Archived = true
	} else {
		s.jobs = slices.Delete(s.jobs, index, index+1)
	}
	if err := s.save(); err != nil {
		s.jobs = previous
		return err
	}
	return nil
}

func (s *HarvestJobs) editableJobIndex(id string) int {
	return slices.IndexFunc(s.jobs, func(job HarvestJob) bool {
		return job.ID == id && !job.Archived && job.State != "countdown" && job.State != "running"
	})
}

func (s *HarvestJobs) archiveHarvestExecution(index int) error {
	job := s.jobs[index]
	if job.FinishedAt == nil {
		return nil
	}
	var archiveID [16]byte
	if _, err := rand.Read(archiveID[:]); err != nil {
		return fmt.Errorf("generate harvest history ID: %w", err)
	}
	// The caller saves the archived execution and updated job together.
	job.ID, job.Archived = hex.EncodeToString(archiveID[:]), true
	s.jobs = append(s.jobs, job)
	return nil
}

// Start takes the input lease and schedules the cancellable countdown.
func (s *HarvestJobs) Start(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.active != "" {
		return errors.New("A job is already active or the desktop is closing.")
	}
	index := s.editableJobIndex(id)
	if index < 0 {
		return errors.New("This job is unavailable.")
	}
	excluded, err := s.excludedRunes()
	if err != nil {
		return err
	}
	// Keep pickup choices fixed for the lifetime of this batch.
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), harvestExcludedRunesKey{}, excluded))
	release, err := s.runner.Acquire(ctx)
	if err != nil {
		cancel()
		return err
	}
	old := s.jobs[index]
	originalLength := len(s.jobs)
	if err := s.archiveHarvestExecution(index); err != nil {
		cancel()
		release()
		return err
	}
	job := &s.jobs[index]
	deadline := time.Now().Add(s.countdown)
	job.State, job.Deadline, job.Reason = "countdown", &deadline, ""
	job.StartedAt, job.FinishedAt, job.Results = nil, nil, []HarvestAttempt{}
	if err := s.save(); err != nil {
		*job = old
		s.jobs = s.jobs[:originalLength]
		cancel()
		release()
		return err
	}
	done := make(chan struct{})
	s.active, s.cancel, s.done = id, cancel, done
	go s.run(ctx, index, job.Attempts, deadline, release, done)
	return nil
}

// Stop requests cancellation of the identified active job.
func (s *HarvestJobs) Stop(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active == "" || s.active != id {
		return false
	}
	s.cancel()
	return true
}

// Active reports whether a job currently owns the input workflow.
func (s *HarvestJobs) Active() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active != ""
}

// Close cancels active input and waits for the job worker to release ownership.
func (s *HarvestJobs) Close(ctx context.Context) error {
	s.mu.Lock()
	s.closed = true
	if s.cancel != nil {
		s.cancel()
	}
	done := s.done
	s.mu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *HarvestJobs) run(ctx context.Context, index, count int, deadline time.Time, release func(), done chan struct{}) {
	state, reason := "ready", ""
	defer func() {
		release()
		s.mu.Lock()
		defer s.mu.Unlock()
		job := &s.jobs[index]
		job.State, job.Reason, job.Deadline = state, reason, nil
		if state != "ready" {
			now := time.Now()
			job.FinishedAt = &now
		}
		if err := s.save(); err != nil {
			job.Reason = err.Error()
		}
		s.cancel()
		s.active, s.cancel, s.done = "", nil, nil
		close(done)
	}()
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return
	case <-timer.C:
	}
	if ctx.Err() != nil {
		return
	}
	if err := s.runner.CheckReady(ctx); err != nil {
		reason = err.Error()
		return
	}
	if ctx.Err() != nil {
		return
	}
	s.mu.Lock()
	now := time.Now()
	job := &s.jobs[index]
	job.State, job.Deadline, job.StartedAt = "running", nil, &now
	err := s.save()
	s.mu.Unlock()
	if err != nil {
		state, reason = "stopped", err.Error()
		return
	}
	state = "completed"
	for number := 1; number <= count; number++ {
		if ctx.Err() != nil {
			state = "stopped"
			return
		}
		if number > 1 {
			if err := s.runner.CheckReady(ctx); err != nil {
				state, reason = "stopped", err.Error()
				return
			}
		}
		start := time.Now()
		result := s.runner.RunAttempt(ctx)
		result.Number, result.Seconds = number, time.Since(start).Seconds()
		if ctx.Err() != nil && result.Reason == "" {
			result.Reason = "Stopped by the operator."
		}
		s.mu.Lock()
		s.jobs[index].Results = append(s.jobs[index].Results, result)
		err := s.save()
		s.mu.Unlock()
		if err != nil {
			state, reason = "stopped", err.Error()
			return
		}
		if ctx.Err() != nil || (result.Reason != "" && !result.Recovered) {
			state, reason = "stopped", result.Reason
			return
		}
	}
}
