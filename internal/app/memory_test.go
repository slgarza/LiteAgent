package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMemoryProposalApprovalAndRecall(t *testing.T) {
	a := newTestApp(t)
	const note = "Use short headings in my status reports."
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []Message `json:"messages"`
			Tools    []ToolDef `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Messages) == 0 {
			t.Error("missing model request payload")
			return
		}
		last := request.Messages[len(request.Messages)-1]
		if last.Role == "tool" {
			if !strings.Contains(last.Content, `"status":"pending"`) {
				t.Error("the model was not told approval was pending")
			}
		} else if strings.Contains(last.Content, "Remember my formatting preference") {
			fmt.Fprintf(w, `{"message":{"tool_calls":[{"function":{"name":"memory_propose","arguments":{"text":%q}}}]}}`, note)
			return
		} else {
			wantMemory := strings.Contains(last.Content, "Check approved notes")
			if got := strings.Contains(last.Content, note); got != wantMemory {
				t.Errorf("memory recall = %v, want %v", got, wantMemory)
			}
			if strings.Contains(last.Content, "Scheduled memory exclusion") {
				for _, def := range request.Tools {
					if def.Function.Name == "memory_propose" {
						t.Error("the scheduled reply was offered memory proposals")
					}
				}
			}
		}
		fmt.Fprint(w, `{"message":{"content":"Done."}}`)
	}))
	defer model.Close()
	if err := a.store.Update(func(st *State) error { st.Config.BaseURL = model.URL; return nil }); err != nil {
		t.Fatal(err)
	}
	first := postChat(t, a, "", "Remember my formatting preference for status reports.")
	waitRun(t, a, first.ID)
	pending := a.store.Snapshot().Memory
	if len(pending) != 1 || !pending[0].Pending || pending[0].RunID != first.ID || pending[0].ChatID != first.ChatID {
		t.Fatal("model proposal did not retain its source as pending")
	}
	if strings.Contains(callAPI(t, a, "GET", "/api/state", nil, nil).Body.String(), note) {
		t.Fatal("unreviewed note was exposed in the proposal tool trace")
	}
	a.wg.Wait()
	reopened, err := openStore(a.dir)
	if err != nil {
		t.Fatal(err)
	}
	a.store = reopened
	waitRun(t, a, postChat(t, a, "", "Check pending notes do not apply.").ID)
	if reply := postChat(t, a, first.ChatID, "/memory pending"); !strings.Contains(reply.Result, note) {
		t.Fatal("proposal is unavailable for review after restart")
	}
	id := pending[0].ID
	postChat(t, a, first.ChatID, "/memory approve "+id)
	postChat(t, a, first.ChatID, "/reset")
	waitRun(t, a, postChat(t, a, first.ChatID, "Check approved notes after reset.").ID)
	waitRun(t, a, postChat(t, a, "", "Check approved notes across chats.").ID)
	a.runMu.Lock()
	scheduled, err := a.beginRun(ChatRequest{Task: "Scheduled memory exclusion."}, "scheduled", nil)
	a.runMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	waitRun(t, a, scheduled.ID)
	postChat(t, a, first.ChatID, "/memory forget "+id)
	waitRun(t, a, postChat(t, a, "", "Check forgotten notes do not apply.").ID)

	source := postChat(t, a, "", "Remember my formatting preference again.")
	waitRun(t, a, source.ID)
	postChat(t, a, source.ChatID, "/memory add Prefer metric units.")
	if response := callAPI(t, a, "DELETE", "/api/chats/"+source.ChatID, nil, nil); response.Code != http.StatusOK {
		t.Fatal("could not delete the source chat")
	}
	remaining := a.store.Snapshot().Memory
	if len(remaining) != 1 || remaining[0].Pending || remaining[0].Text != "Prefer metric units." {
		t.Fatal("deletion kept a pending proposal or removed an approved note")
	}
}

func TestMemoryCommandsKeepCredentialsOutOfChat(t *testing.T) {
	a := newTestApp(t)
	const secret = "test-credential-for-memory"
	if err := a.store.Update(func(st *State) error { st.Config.APIKey = secret; return nil }); err != nil {
		t.Fatal(err)
	}
	request := ChatRequest{Message: "/memory add Keep " + secret}
	w := callAPI(t, a, "POST", "/api/chat", request, nil)
	if w.Code != http.StatusBadRequest || strings.Contains(w.Body.String(), secret) || len(a.store.Snapshot().Memory) != 0 {
		t.Fatal("a saved credential was accepted or exposed by memory")
	}
	run := postChat(t, a, "", "/memory add Please use metric units.")
	if run.Task != "/memory add [note]" || len(a.store.Snapshot().Memory) != 1 {
		t.Fatal("manual notes were not saved separately from the command echo")
	}
	listed := postChat(t, a, run.ChatID, "/memory list")
	if !strings.Contains(listed.Result, "Please use metric units.") {
		t.Fatal("manual note is missing from /memory list")
	}
}
