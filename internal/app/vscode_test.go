package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestVSCodeBridgeProtocol(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer fixture-bridge-token" {
			t.Error("bridge endpoint or token missing")
		}
		var body struct {
			Model    string           `json:"model"`
			Messages []map[string]any `json:"messages"`
			Tools    []ToolDef        `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		call := body.Messages[1]["tool_calls"].([]any)[0].(map[string]any)
		if call["id"] != "call-1" || call["function"].(map[string]any)["arguments"] != `{"path":"~/report.txt"}` || body.Messages[2]["tool_call_id"] != "call-1" || len(body.Tools) != 1 {
			t.Error("VS Code tool history was not encoded as OpenAI chat")
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":"","tool_calls":[{"id":"call-2","type":"function","function":{"name":"filesystem_stat","arguments":"{}"}}]}}]}`)
	}))
	defer server.Close()
	c := defaultConfig()
	c.Provider, c.Model, c.BaseURL, c.APIKey = "vscode", "fixture/model", server.URL, "fixture-bridge-token"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	messages := []Message{{Role: "user", Content: "Read"}, {Role: "assistant", ToolCalls: []ToolCall{{ID: "call-1", Type: "function", Function: FunctionCall{Name: "filesystem_read", Arguments: json.RawMessage(`{"path":"~/report.txt"}`)}}}}, {Role: "tool", ToolCallID: "call-1", Content: "Report"}}
	result, err := complete(context.Background(), c, messages, []ToolDef{{Type: "function", Function: FunctionDef{Name: "filesystem_stat", Parameters: map[string]any{"type": "object"}}}})
	if err != nil || len(result.ToolCalls) != 1 || result.ToolCalls[0].ID != "call-2" {
		t.Fatalf("bridge result: %+v, %v", result, err)
	}
	if !reflect.DeepEqual(reasoningModes("vscode"), []string{"auto"}) {
		t.Fatal("bridge exposed unsupported reasoning settings")
	}
	c.MaxTokens = 100
	if c.Validate() == nil {
		t.Fatal("unsupported output limit accepted")
	}
}

func TestVSCodeConnectionClearsUnsupportedOverrides(t *testing.T) {
	c := defaultConfig()
	temperature := 0.4
	c.Temperature, c.MaxTokens, c.Reasoning = &temperature, 100, "high"
	p := Connection{Provider: "vscode", BaseURL: providerURL("vscode"), Model: "fixture/model"}
	c = p.config(c)
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Temperature != nil || c.MaxTokens != 0 || c.reasoningMode() != "auto" {
		t.Fatal("incompatible generation options carried into VS Code")
	}
}

func TestVSCodeUsagePerReplyAndConversation(t *testing.T) {
	a := newTestApp(t)
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			fmt.Fprint(w, `{"liteagent_usage_estimate":{"input_tokens":75,"output_tokens":5},"choices":[{"message":{"tool_calls":[{"id":"history","function":{"name":"conversation_history","arguments":"{}"}}]}}]}`)
		case 2:
			fmt.Fprint(w, `{"liteagent_usage_estimate":{"input_tokens":100,"output_tokens":8},"choices":[{"message":{"content":"Done."}}]}`)
		case 3:
			fmt.Fprint(w, `{"liteagent_usage_estimate":{"input_tokens":120},"choices":[{"message":{"tool_calls":[{"id":"usage","function":{"name":"conversation_usage","arguments":"{}"}}]}}]}`)
		case 4:
			var request struct {
				Messages []Message `json:"messages"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Messages) == 0 {
				t.Error("missing tool response", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			last := request.Messages[len(request.Messages)-1]
			var counts struct {
				Session conversationUsageSummary `json:"session"`
				Reply   struct {
					Metrics RunMetrics `json:"metrics"`
				} `json:"reply"`
			}
			if err := json.Unmarshal([]byte(last.Content), &counts); err != nil || last.Role != "tool" || last.ToolCallID != "usage" {
				t.Errorf("usage unavailable to agent: %q (%v)", last.Content, err)
			}
			if counts.Session.Requests != 3 || counts.Session.UsageReports != 0 || counts.Session.EstimatedInputs != 3 || counts.Session.EstimatedOutputs != 2 || tokenTotalsText(counts.Session.Totals.EstimatedInput, counts.Session.Totals.EstimatedOutput) != "295 in / 13 out" || tokenTotalsText(counts.Reply.Metrics.Totals.EstimatedInput, counts.Reply.Metrics.Totals.EstimatedOutput) != "175 in / 13 out" {
				t.Errorf("wrong agent usage snapshot: %s", last.Content)
			}
			fmt.Fprint(w, `{"liteagent_usage_estimate":{"input_tokens":160,"output_tokens":9},"choices":[{"message":{"content":"Read usage."}}]}`)
		default:
			t.Error("unexpected inference request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer model.Close()
	if err := a.store.Update(func(st *State) error {
		st.Config.Provider, st.Config.BaseURL, st.Config.Model, st.Config.APIKey = "vscode", model.URL, "fixture/model", "synthetic-bridge-token"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	first := postChat(t, a, "", "Read the previous actions.")
	if done := waitRun(t, a, first.ID); done.Status != "completed" {
		t.Fatal(done.Status, done.Result)
	}
	second := postChat(t, a, first.ChatID, "How many tokens did you use?")
	if done := waitRun(t, a, second.ID); done.Status != "completed" {
		t.Fatal(done.Status, done.Result)
	}
	status := postChat(t, a, first.ChatID, "/status")
	for _, want := range []string{"455 in / 22 out · coverage 4/4 input, 3/4 output", "280 in / 9 out · coverage 2/2 input, 1/2 output", "0/4 model requests have reported usage", "160 estimated input tokens"} {
		if !strings.Contains(status.Result, want) {
			t.Errorf("status missed %q", want)
		}
	}
	if _, err := a.conversationUsage(context.Background(), Run{ChatID: "other-chat"}, first.ID); err == nil {
		t.Fatal("read usage for a reply in another conversation")
	}
	reloaded, err := openStore(a.dir)
	if err != nil {
		t.Fatal(err)
	}
	summary, _ := collectConversationUsage(reloaded.Snapshot().Runs, first.ChatID)
	if summary.EstimatedOutputs != 3 || tokenTotalsText(summary.Totals.EstimatedInput, summary.Totals.EstimatedOutput) != "455 in / 22 out" {
		t.Fatal("bridge usage did not survive reload")
	}
}

func TestVSCodeFailedReplyKeepsBridgeUsageEstimate(t *testing.T) {
	a := newTestApp(t)
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprint(w, `{"error":{"type":"bridge_error","message":"The model returned an empty response."},"liteagent_usage_estimate":{"input_tokens":75},"usage":{"prompt_tokens":100,"completion_tokens":8}}`)
	}))
	defer model.Close()
	if err := a.store.Update(func(st *State) error {
		st.Config.Provider, st.Config.BaseURL, st.Config.Model = "vscode", model.URL, "fixture/model"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	run := postChat(t, a, "", "Send a test prompt.")
	done := waitRun(t, a, run.ID)
	if done.Status != "failed" || done.Result != "VS Code bridge HTTP 502: The model returned an empty response." || calls.Load() != 1 {
		t.Fatalf("unexpected reply: %s, %s (%d model calls)", done.Status, done.Result, calls.Load())
	}
	m := done.Metrics
	if m == nil || m.Requests != 1 || m.UsageReports != 0 || m.EstimatedInputs != 1 || m.EstimatedOutputs != 0 ||
		m.LastUsage.reported() || m.LastUsage.EstimatedInput == nil || *m.LastUsage.EstimatedInput != 75 || m.LastUsage.EstimatedOutput != nil {
		t.Fatalf("incorrect metrics for failed reply: %+v", m)
	}
	status := postChat(t, a, run.ChatID, "/status")
	if !strings.Contains(status.Result, "75 in / not reported out · coverage 1/1 input, 0/1 output") {
		t.Fatal("failed reply's measured input missing from status")
	}
}
