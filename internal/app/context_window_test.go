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
)

func TestContextCapacityFromProviderMetadata(t *testing.T) {
	for _, test := range []struct {
		provider, path, body string
		want                 contextLimits
	}{
		{"ollama", "/api/show", `{"model_info":{"general.architecture":"qwen3","qwen3.context_length":65536,"clip.context_length":64}}`, contextLimits{Window: 65536}},
		{"ollama", "/api/show", `{"model_info":{"general.architecture":"qwen3","qwen3.context_length":"32768"}}`, contextLimits{}},
		{"anthropic", "/v1/models/fixture", `{"max_input_tokens":200000,"max_tokens":8192}`, contextLimits{Input: 200000}},
		{"openai", "/models/fixture", `{"context_length":16384,"max_model_len":8192}`, contextLimits{Window: 8192}},
		{"openai-responses", "/models/fixture", `{"id":"fixture"}`, contextLimits{}},
		{"vscode", "/models", `{"data":[{"id":"other","max_input_tokens":4096},{"id":"fixture","max_input_tokens":8192}]}`, contextLimits{Input: 8192}},
		{"vscode", "/models", `{"data":[{"id":"fixture"}]}`, contextLimits{}},
	} {
		t.Run(test.provider+"/"+test.body, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != test.path {
					t.Errorf("metadata path %q, want %q", r.URL.Path, test.path)
				}
				fmt.Fprint(w, test.body)
			}))
			defer server.Close()
			c := defaultConfig()
			c.Provider, c.Model, c.BaseURL = test.provider, "fixture", server.URL
			info, err := modelReasoning(context.Background(), c)
			if err != nil || info.context != test.want {
				t.Fatalf("reported context %+v, want %+v (%v)", info.context, test.want, err)
			}
		})
	}
}

func TestModelContextKeepsNewestPairsAndLiveProtocol(t *testing.T) {
	original := []Message{
		{Role: "system", Content: "Fixed instructions"},
		{Role: "user", Content: strings.Repeat("old question ", 100)},
		{Role: "assistant", Content: strings.Repeat("old answer ", 100)},
		{Role: "user", Content: "Latest previous question"},
		{Role: "assistant", Content: "Latest previous answer"},
		{Role: "user", Content: "Current request"},
	}
	out, p := projectContext(compactMessages(original), 5, nil, modelRequestContext{InputBudget: 400})
	if len(out) != 4 || out[1].Content != original[3].Content || out[2].Content != original[4].Content || out[3].Content != original[5].Content || p.HistoryTurns != 1 || p.TrimmedTurns != 1 || p.EstimatedInput > 400 {
		t.Fatalf("latest pair lost or mislabeled: %+v, %+v", out, p)
	}
	const call = "fixture-call-id"
	result := "Headline" + strings.Repeat(" contenido 漢字 ", 200) + "Final result"
	live := []Message{
		{Role: "assistant", Blocks: []map[string]any{{"type": "reasoning", "encrypted_content": "fixture-reasoning"}}, ToolCalls: []ToolCall{{ID: call}}},
		{Role: "tool", ToolCallID: call, ToolName: "fixture", Content: result, HistoryRunID: "run", HistoryEvent: 2},
		{Role: "user", Content: "Latest steering instruction"},
	}
	original = append(original, live...)
	out, p = projectContext(compactMessages(original), 5, nil, modelRequestContext{InputBudget: 600})
	if p.HistoryTurns != 0 || p.TrimmedTurns != 2 || p.CompactedTools != 1 || p.EstimatedInput > 600 || len(out) != 5 {
		t.Fatalf("incorrect projection: %+v, %d messages", p, len(out))
	}
	if out[0].Content != original[0].Content || out[1].Content != original[5].Content || out[2].ToolCalls[0].ID != call || out[2].Blocks[0]["encrypted_content"] != "fixture-reasoning" || out[3].ToolCallID != call || out[4].Content != live[2].Content {
		t.Fatal("projection changed the live request, opaque reasoning, tool pairing or steering")
	}
	for _, want := range []string{"Headline", "Final result", `conversation_history(run_id="run", event_index=2)`} {
		if !strings.Contains(out[3].Content, want) {
			t.Fatalf("projection lost %q", want)
		}
	}
	if original[7].Content != result {
		t.Fatal("original tool result changed")
	}
	out, p = projectContext(compactMessages(original), 5, nil, modelRequestContext{})
	if len(out) != len(original) || out[7].Content != result || p.TrimmedTurns != 0 || p.CompactedTools != 0 || p.HistoryTurns != 2 {
		t.Fatalf("unknown capacity changed the baseline: %+v", p)
	}
}

func TestConfiguredAndReportedContextLimitsKeepOutputReserve(t *testing.T) {
	c := defaultConfig()
	c.ContextTokens, c.MaxTokens = 16384, 1024
	p := requestContext(c, contextLimits{Window: 8192})
	if p.Capacity != 8192 || p.CapacityKind != "reported window" || p.InputBudget != 8192-1024-409 {
		t.Fatalf("unexpected adaptive window %+v", p)
	}
	p = requestContext(c, contextLimits{Window: 65536})
	if p.Capacity != 16384 || p.CapacityKind != "configured window" || p.InputBudget != 16384-1024-819 {
		t.Fatalf("unexpected configured window %+v", p)
	}
	c.Provider = "vscode"
	p = requestContext(c, contextLimits{Input: 8192})
	if p.Capacity != 8192 || p.CapacityKind != "reported input limit" || p.InputBudget != 8192-409 {
		t.Fatalf("unexpected input-only limit %+v", p)
	}
}

func TestChatAdaptsToModelWindowWithoutChangingSavedTurns(t *testing.T) {
	a := newTestApp(t)
	var probes, completions atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/show":
			probes.Add(1)
			fmt.Fprint(w, `{"model_info":{"general.architecture":"fixture","fixture.context_length":8192}}`)
		case "/api/chat":
			completions.Add(1)
			var request struct {
				Messages []Message
				Options  struct {
					NumContext int `json:"num_ctx"`
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
				return
			}
			if request.Options.NumContext != 8192 || len(request.Messages) < 2 || !strings.Contains(request.Messages[len(request.Messages)-1].Content, "new user request") {
				t.Error("input or model context size was changed incorrectly")
			}
			for _, m := range request.Messages {
				if strings.Contains(m.Content, "Oldest fixture question") {
					t.Error("oldest saved pair did not fit the window")
				}
			}
			fmt.Fprint(w, `{"message":{"content":"Done"},"prompt_eval_count":6500,"eval_count":3}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer model.Close()
	const chat = "fixture-chat"
	oldest := "Oldest fixture question " + strings.Repeat("repeated facts ", 180)
	err := a.store.Update(func(st *State) error {
		st.Config.BaseURL = model.URL
		st.Config.ContextTokens = 16384
		st.Chats = []Chat{{ID: chat}}
		st.Runs = []Run{
			{ID: "newer", ChatID: chat, Origin: "user", Status: "completed", Task: "Recent question", Result: "Recent answer"},
			{ID: "oldest", ChatID: chat, Origin: "user", Status: "completed", Task: oldest, Result: strings.Repeat("saved findings ", 300)},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	run := waitRun(t, a, postChat(t, a, chat, "new user request").ID)
	if run.Status != "completed" || probes.Load() != 1 || completions.Load() != 1 || run.Metrics == nil || run.Metrics.LastContext == nil || run.Metrics.LastContext.TrimmedTurns < 1 || run.ContextLimit != 8192 {
		t.Fatalf("unexpected run: status=%s probes=%d requests=%d metrics=%+v", run.Status, probes.Load(), completions.Load(), run.Metrics)
	}
	reopened, err := openStore(a.dir)
	if err != nil {
		t.Fatal(err)
	}
	st := reopened.Snapshot()
	if st.Runs[0].Metrics.LastContext.TrimmedTurns < 1 || st.Runs[2].Task != oldest || st.Config.ContextTokens != 16384 {
		t.Fatal("the selected capacity changed saved messages or settings")
	}
	report := callAPI(t, a, "GET", "/api/status?chat_id="+chat, nil, nil)
	if !strings.Contains(report.Body.String(), "Last request context") || !strings.Contains(report.Body.String(), "estimated input tokens") {
		t.Fatal("status did not show the saved projection")
	}
}
