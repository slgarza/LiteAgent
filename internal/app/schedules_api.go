package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

func (a *App) createSchedule(s Schedule) (Schedule, error) {
	if len(s.RequestID) > 128 {
		return s, errors.New("request_id is too long")
	}
	// Hash the submitted definition before generated IDs/defaults are applied.
	definition := s
	definition.RequestID = ""
	definition.RequestHash = ""
	raw, _ := json.Marshal(definition)
	s.RequestHash = fmt.Sprintf("%x", sha256.Sum256(raw))
	duplicate := func(st State) (Schedule, bool, error) {
		if s.RequestID == "" {
			return Schedule{}, false, nil
		}
		for _, old := range st.Schedules {
			if old.RequestID == s.RequestID {
				if old.RequestHash != s.RequestHash {
					return Schedule{}, false, errors.New("request_id already used for another schedule")
				}
				return old, true, nil
			}
		}
		return Schedule{}, false, nil
	}
	if old, found, err := duplicate(a.store.Snapshot()); found || err != nil {
		return old, err
	}
	s.ID = newID()
	err := a.store.Update(func(st *State) error {
		if old, found, err := duplicate(*st); found || err != nil {
			if found {
				s = old
			}
			return err
		}
		if len(st.Schedules) >= 100 {
			return errors.New("schedule limit reached")
		}
		if err := validateSchedule(&s, st, nil); err != nil {
			return err
		}
		if s.ChatID == "" {
			s.ChatID = newID()
			st.Chats = append([]Chat{{ID: s.ChatID, Title: s.Title, CreatedAt: now(), UpdatedAt: now(), SkillIDs: []string{}}}, st.Chats...)
		}
		found := false
		for _, c := range st.Chats {
			if c.ID == s.ChatID {
				found = true
				break
			}
		}
		if !found {
			return errors.New("conversation not found")
		}
		for _, e := range st.Schedules {
			if sameSchedule(e, s) {
				return errors.New("this schedule already exists")
			}
		}
		st.Schedules = append(st.Schedules, s)
		return nil
	})
	return s, err
}

func sameTiming(a, b Schedule) bool {
	return a.Repeat == b.Repeat && a.Timezone == b.Timezone && a.Time == b.Time && a.Cron == b.Cron && a.Date == b.Date
}

func sameSchedule(a, b Schedule) bool {
	return a.Enabled && a.ChatID == b.ChatID && a.Kind == b.Kind && a.Title == b.Title &&
		a.Task == b.Task && a.SkillID == b.SkillID && sameTiming(a, b) && slices.Equal(a.Steps, b.Steps)
}

func validateSchedule(s *Schedule, st *State, previous *Schedule) error {
	s.Title, s.Task = strings.TrimSpace(s.Title), strings.TrimSpace(s.Task)
	if s.Title == "" || len(s.Title) > 1000 || len(s.Task) > 12000 {
		return errors.New("provide a title up to 1000 characters and a task up to 12000 characters")
	}
	switch s.Kind {
	case "reminder":
	case "skill":
		if _, err := selectedSkills(*st, []string{s.SkillID}); err != nil {
			return errors.New("install or enable the skill before scheduling it")
		}
	case "task":
		if s.Task == "" {
			return errors.New("a scheduled task needs instructions")
		}
	case "procedure":
		s.Steps = slices.Clone(s.Steps)
		normalizeProcedureSteps(s.Steps)
		if _, err := resolveProcedure(st, s.Steps); err != nil {
			return err
		}
	default:
		return errors.New("kind must be reminder, skill, task or procedure")
	}
	if s.Kind != "skill" {
		s.SkillID = ""
	}
	if s.Kind != "procedure" {
		if len(s.Steps) > 0 {
			return errors.New("only a procedure accepts steps")
		}
		s.Steps = nil
	} else {
		s.Task = ""
	}
	if s.Timezone == "" {
		s.Timezone = st.Config.Timezone
	}
	if s.Repeat != "cron" {
		s.Cron = ""
	}
	if s.Repeat != "once" {
		s.Date = ""
	}
	if s.Repeat == "manual" {
		s.Time = ""
	}
	if previous != nil && sameTiming(*s, *previous) {
		s.NextRun = previous.NextRun
		return nil
	}
	return setScheduleNext(s)
}

func setScheduleNext(s *Schedule) error {
	next, err := nextOccurrence(*s, time.Now())
	if err != nil {
		return err
	}
	s.NextRun = ""
	if !next.IsZero() {
		s.NextRun = next.Format(time.RFC3339)
	}
	return nil
}

type scheduleDefinition struct {
	RequestID string          `json:"request_id,omitempty"`
	ChatID    string          `json:"chat_id"`
	Title     string          `json:"title"`
	Kind      string          `json:"kind"`
	Time      string          `json:"time"`
	Date      string          `json:"date"`
	Repeat    string          `json:"repeat"`
	Cron      string          `json:"cron"`
	Timezone  string          `json:"timezone"`
	SkillID   string          `json:"skill_id"`
	Task      string          `json:"task"`
	Steps     []ProcedureStep `json:"steps"`
}

func (d scheduleDefinition) apply(s *Schedule) {
	s.Title, s.Kind, s.SkillID, s.Task, s.Steps = d.Title, d.Kind, d.SkillID, d.Task, d.Steps
	s.Time, s.Date, s.Repeat, s.Cron, s.Timezone = d.Time, d.Date, d.Repeat, d.Cron, d.Timezone
}

func (a *App) replaceSchedule(id string, definition scheduleDefinition) (Schedule, error) {
	var updated Schedule
	err := a.store.Update(func(st *State) error {
		for i, current := range st.Schedules {
			if current.ID != id {
				continue
			}
			if current.LastStatus == "running" {
				return errors.New("wait for the execution to finish before editing")
			}
			updated = current
			definition.apply(&updated)
			if err := validateSchedule(&updated, st, &current); err != nil {
				return err
			}
			for j, existing := range st.Schedules {
				if i != j && updated.Enabled && sameSchedule(existing, updated) {
					return errors.New("this schedule already exists")
				}
			}
			st.Schedules[i] = updated
			return nil
		}
		return errors.New("schedule not found")
	})
	return updated, err
}

func (a *App) updateSchedule(id, action string) error {
	return a.store.Update(func(st *State) error {
		for i := range st.Schedules {
			s := &st.Schedules[i]
			if s.ID != id {
				continue
			}
			switch action {
			case "delete":
				if s.LastStatus == "running" {
					return errors.New("stop the scheduled execution before deleting it")
				}
				st.Schedules = append(st.Schedules[:i], st.Schedules[i+1:]...)
			case "pause":
				s.Enabled = false
			case "resume":
				if s.LastStatus == "running" {
					return errors.New("wait for the scheduled execution to finish")
				}
				if err := validateSchedule(s, st, nil); err != nil {
					return err
				}
				s.Enabled = true
				s.LastError = ""
			default:
				return errors.New("action must be pause, resume or delete")
			}
			return nil
		}
		return errors.New("schedule not found")
	})
}

func (a *App) recordScheduleReminder(s Schedule, claim func(*State) error) (Run, error) {
	run := Run{ID: newID(), ChatID: s.ChatID, Origin: "reminder", Task: "Scheduled reminder", Status: "completed", CreatedAt: now(), FinishedAt: now(), Result: s.Title, Events: []Event{}, SkillIDs: []string{}, ScheduleID: s.ID, ScheduledFor: s.NextRun}
	return a.recordRun(run, claim)
}
func linkSchedule(st *State, run Run) {
	for i := range st.Schedules {
		if st.Schedules[i].ID == run.ScheduleID {
			st.Schedules[i].LastRunID = run.ID
			st.Schedules[i].LastStatus = run.Status
			if run.Status != "running" {
				st.Schedules[i].LastFinishedAt = run.FinishedAt
			}
		}
	}
}

func (a *App) schedulesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		sendJSON(w, 200, a.store.Snapshot().Schedules)
		return
	}
	a.runMu.Lock()
	defer a.runMu.Unlock()
	if r.Method == "POST" && r.PathValue("id") == "" {
		// Accept definition fields only; execution metadata is owned by the scheduler.
		var input scheduleDefinition
		if err := decode(w, r, &input); err != nil {
			fail(w, 400, err)
			return
		}
		s := Schedule{RequestID: input.RequestID, ChatID: input.ChatID, Enabled: true}
		input.apply(&s)
		s, err := a.createSchedule(s)
		if err != nil {
			fail(w, 400, err)
			return
		}
		sendJSON(w, 201, s)
		return
	}
	var input struct {
		Action   string              `json:"action"`
		Schedule *scheduleDefinition `json:"schedule,omitempty"`
	}
	if err := decode(w, r, &input); err != nil {
		fail(w, 400, err)
		return
	}
	id := r.PathValue("id")
	if input.Action == "update" {
		if input.Schedule == nil {
			fail(w, 400, errors.New("provide the updated schedule definition"))
			return
		}
		s, err := a.replaceSchedule(id, *input.Schedule)
		if err != nil {
			fail(w, 400, err)
			return
		}
		sendJSON(w, 200, s)
		return
	}
	if input.Action == "run" {
		for _, s := range a.store.Snapshot().Schedules {
			if s.ID == id {
				// A manual run leaves the next scheduled occurrence unchanged.
				if a.active != "" {
					fail(w, 409, errors.New("wait for the current execution"))
					return
				}
				run, err := a.launchSchedule(s, time.Now(), false)
				if err != nil {
					fail(w, 400, err)
					return
				}
				sendJSON(w, 202, run)
				return
			}
		}
		fail(w, 404, errors.New("schedule not found"))
		return
	}
	if err := a.updateSchedule(id, input.Action); err != nil {
		fail(w, 400, err)
		return
	}
	sendJSON(w, 200, map[string]bool{"saved": true})
}
