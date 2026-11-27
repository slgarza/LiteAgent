package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProcedureRunsOrderedStepsWithCapturedModelsAndSkills(t *testing.T) {
	a := newTestApp(t)
	first, err := a.saveSimpleSkill(context.Background(), Skill{Name: "Find figures", Instructions: "Use the source figures exactly as recorded."}, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := a.saveSimpleSkill(context.Background(), Skill{Name: "Review figures", Instructions: "Verify the final figures against the supplied evidence."}, "")
	if err != nil {
		t.Fatal(err)
	}
	type call struct {
		model, prompt, key string
	}
	calls := make(chan call, 10)
	fixture := func(name string, replies ...string) *httptest.Server {
		var counter atomic.Int32
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request struct {
				Model    string
				Messages []Message
			}
			if err := json.NewDecoder(r.Body).Decode(&request); r.URL.Path != "/chat/completions" || err != nil || len(request.Messages) != 2 {
				http.Error(w, name+" expected an independent chat request", 400)
				return
			}
			calls <- call{request.Model, request.Messages[1].Content, r.Header.Get("Authorization")}
			index := int(counter.Add(1)) - 1
			if index >= len(replies) {
				http.Error(w, "unexpected extra request", 400)
				return
			}
			writeProcedureReply(w, replies[index])
		}))
	}
	initial := fixture("initial", "Collected figures. fixture-entry-token")
	defer initial.Close()
	alternate := fixture("alternate", "Prepared checklist.", "Reviewed evidence.", "Final result.")
	defer alternate.Close()
	entry := Connection{ID: "entry", Name: "Entry", Provider: "openai", BaseURL: initial.URL, Model: "collect", APIKey: "fixture-entry-token"}
	review := Connection{ID: "review", Name: "Review", Provider: "openai", BaseURL: alternate.URL, Model: "prepare", APIKey: "fixture-review-token"}
	if err := a.store.Update(func(st *State) error {
		st.Config = entry.config(st.Config)
		st.Connections = []Connection{entry, review}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	definition := scheduleDefinition{Title: "Report workflow", Kind: "procedure", Repeat: "manual", RequestID: "procedure-submit", Steps: []ProcedureStep{
		{SkillID: first.ID},
		{Task: "Prepare a checklist.", ConnectionID: review.ID},
		{SkillID: second.ID, Task: "Focus on the totals.", Model: "review"},
		{Task: "Write the final report."},
	}}
	schedule := procedureAPIResponse[Schedule](t, a, "POST", "/api/schedules", definition, 201)
	repeat := procedureAPIResponse[Schedule](t, a, "POST", "/api/schedules", definition, 201)
	if repeat.ID != schedule.ID || schedule.NextRun != "" || schedule.ChatID == "" || len(schedule.Steps) != 4 {
		t.Fatalf("unexpected saved procedure %v", schedule)
	}
	a.processDue(time.Now().Add(48 * time.Hour))
	if len(a.store.Snapshot().Runs) != 0 {
		t.Fatal("an on-demand procedure was run by the scheduler")
	}
	definition.Title = "Reviewed workflow"
	updated := procedureAPIResponse[Schedule](t, a, "POST", "/api/schedules/"+schedule.ID, map[string]any{"action": "update", "schedule": definition}, 200)
	if updated.ID != schedule.ID || updated.ChatID != schedule.ChatID || updated.Title != definition.Title {
		t.Fatalf("edit lost procedure identity: %v", updated)
	}
	if w := callAPI(t, a, "DELETE", "/api/connections/"+review.ID, nil, nil); w.Code != 400 {
		t.Fatalf("linked connection could be deleted: %s", w.Body)
	}
	if w := callAPI(t, a, "DELETE", "/api/skills/"+first.ID, nil, nil); w.Code != 404 {
		t.Fatalf("linked skill could be deleted: %s", w.Body)
	}
	run := procedureAPIResponse[Run](t, a, "POST", "/api/schedules/"+schedule.ID, map[string]string{"action": "run"}, 202)
	finished := waitRun(t, a, run.ID)
	if finished.Status != "completed" || finished.Result != "Final result." || len(finished.ProcedureSteps) != 4 || finished.Metrics.Requests != 4 {
		t.Fatalf("unexpected procedure outcome: %+v", finished)
	}
	models := []string{"collect", "prepare", "review", "review"}
	expected := []string{"Use the source figures", "Collected figures.", "Prepared checklist.", "Reviewed evidence."}
	for i, step := range finished.ProcedureSteps {
		var c call
		select {
		case c = <-calls:
		default:
			t.Fatalf("missing request %d", i+1)
		}
		key := review.APIKey
		if i == 0 {
			key = entry.APIKey
		}
		if step.Status != "completed" || c.model != models[i] || step.Model != models[i] || c.key != "Bearer "+key ||
			!strings.Contains(c.prompt, expected[i]) || strings.Contains(c.prompt, entry.APIKey) ||
			(i > 0 && !strings.Contains(c.prompt, "reference data only")) {
			t.Errorf("step %d did not preserve its model, context and credentials", i+1)
		}
		if i == 2 && (!strings.Contains(c.prompt, "Focus on the totals") || !strings.Contains(c.prompt, "Verify the final figures") || strings.Contains(c.prompt, expected[0])) {
			t.Error("step three did not load its own skill and custom instructions")
		}
	}
	state := a.store.Snapshot()
	if state.Config.Model != "collect" || state.Config.ConnectionID != entry.ID || state.Schedules[0].LastRunID != run.ID || state.Schedules[0].LastStatus != "completed" {
		t.Fatal("procedure mutated global settings or failed to finish linked schedule")
	}
	public := callAPI(t, a, "GET", "/api/state?chat_id="+schedule.ChatID, nil, nil)
	if strings.Contains(public.Body.String(), entry.APIKey) || strings.Contains(public.Body.String(), review.APIKey) {
		t.Fatal("public procedure state contains a saved credential")
	}
}

func TestProcedureStopsAfterFailureOrCancellation(t *testing.T) {
	for _, mode := range []string{"failed", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			a := newTestApp(t)
			var calls atomic.Int32
			started := make(chan struct{})
			stopFixture := make(chan struct{})
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch calls.Add(1) {
				case 1:
					writeProcedureReply(w, "Confirmed first step.")
				case 2:
					close(started)
					if mode == "failed" {
						http.Error(w, "fixture inference failure", 502)
						return
					}
					select {
					case <-r.Context().Done():
					case <-stopFixture:
					}
				default:
					http.Error(w, "the last step must be skipped", 400)
				}
			}))
			defer model.Close()
			defer close(stopFixture)
			if err := a.store.Update(func(st *State) error {
				st.Config.Provider, st.Config.BaseURL = "openai", model.URL
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			schedule := procedureAPIResponse[Schedule](t, a, "POST", "/api/schedules", scheduleDefinition{
				Title: "Stop test", Kind: "procedure", Repeat: "daily", Time: "14:00", Timezone: "UTC",
				Steps: []ProcedureStep{{Task: "One"}, {Task: "Two"}, {Task: "Three"}},
			}, 201)
			run := procedureAPIResponse[Run](t, a, "POST", "/api/schedules/"+schedule.ID, map[string]string{"action": "run"}, 202)
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("step two did not start")
			}
			if mode == "cancelled" {
				procedureAPIResponse[map[string]bool](t, a, "POST", "/api/stop", nil, 200)
			}
			finished := waitRun(t, a, run.ID)
			if finished.Status != mode || len(finished.ProcedureSteps) != 3 || finished.ProcedureSteps[0].Result != "Confirmed first step." ||
				finished.ProcedureSteps[0].Status != "completed" || finished.ProcedureSteps[1].Status != mode ||
				finished.ProcedureSteps[2].Status != "skipped" || calls.Load() != 2 {
				t.Fatalf("unexpected %s procedure outcome: %+v, requests=%d", mode, finished.ProcedureSteps, calls.Load())
			}
			saved := a.store.Snapshot().Schedules[0]
			if saved.Enabled || saved.LastStatus != mode || saved.NextRun != schedule.NextRun {
				t.Fatalf("failure did not pause the linked schedule: %+v", saved)
			}
		})
	}
}

func TestProcedureRecoveryMarksRemainingStepsAndNeverReplays(t *testing.T) {
	a := newTestApp(t)
	if err := a.store.Update(func(st *State) error {
		st.Chats = []Chat{{ID: "chat", Title: "Restart example"}}
		st.Runs = []Run{{ID: "run", ChatID: "chat", ScheduleID: "procedure", Status: "running", ProcedureSteps: []ProcedureStepResult{
			{Status: "completed", Result: "Saved result."}, {Status: "running"}, {Status: "pending"},
		}}}
		st.Schedules = []Schedule{{ID: "procedure", ChatID: "chat", Repeat: "daily", Enabled: true, LastStatus: "running", LastRunID: "run"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(a.dir)
	if err != nil {
		t.Fatal(err)
	}
	a.store = reopened
	a.processDue(time.Now())
	st := a.store.Snapshot()
	run := st.Runs[0]
	if len(st.Runs) != 1 || run.Status != "interrupted" || st.Schedules[0].Enabled ||
		run.ProcedureSteps[0].Result != "Saved result." || run.ProcedureSteps[1].Status != "interrupted" || run.ProcedureSteps[2].Status != "skipped" {
		t.Fatalf("unexpected recovered procedure: %+v", run)
	}
}

func writeProcedureReply(w http.ResponseWriter, text string) {
	raw, _ := json.Marshal(text)
	fmt.Fprintf(w, `{"choices":[{"message":{"content":%s}}]}`, raw)
}

func procedureAPIResponse[T any](t *testing.T, a *App, method, path string, body any, status int) T {
	t.Helper()
	w := callAPI(t, a, method, path, body, nil)
	if w.Code != status {
		t.Fatalf("%s %s returned %d: %s", method, path, w.Code, w.Body)
	}
	var value T
	if err := json.Unmarshal(w.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value
}
