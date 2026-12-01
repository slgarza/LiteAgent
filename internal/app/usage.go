package app

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Nil means unavailable, including on older saved runs. Estimates come from
// tokenizing bridge-visible content and are separate from provider usage.
type TokenUsage struct {
	Input           *int64 `json:"input,omitempty"`
	Output          *int64 `json:"output,omitempty"`
	Cached          *int64 `json:"cached,omitempty"`
	CacheWrite      *int64 `json:"cache_write,omitempty"`
	Reasoning       *int64 `json:"reasoning,omitempty"`
	EstimatedInput  *int64 `json:"estimated_input,omitempty"`
	EstimatedOutput *int64 `json:"estimated_output,omitempty"`
}

type RunMetrics struct {
	Requests         int                  `json:"requests"`
	UsageReports     int                  `json:"usage_reports"`
	EstimatedInputs  int                  `json:"estimated_inputs,omitempty"`
	EstimatedOutputs int                  `json:"estimated_outputs,omitempty"`
	Totals           TokenUsage           `json:"totals"`
	LastUsage        TokenUsage           `json:"last_usage"`
	ModelTimeMS      int64                `json:"model_time_ms"`
	LastRequestAt    string               `json:"last_request_at,omitempty"`
	LastContext      *modelRequestContext `json:"last_context,omitempty"`
}

func tokenSum(a, b *int64) *int64 {
	if a == nil && b == nil {
		return nil
	}
	var n int64
	if a != nil {
		n += *a
	}
	if b != nil {
		n += *b
	}
	return &n
}
func (u *TokenUsage) add(v TokenUsage) {
	u.Input = tokenSum(u.Input, v.Input)
	u.Output = tokenSum(u.Output, v.Output)
	u.Cached = tokenSum(u.Cached, v.Cached)
	u.CacheWrite = tokenSum(u.CacheWrite, v.CacheWrite)
	u.Reasoning = tokenSum(u.Reasoning, v.Reasoning)
	u.EstimatedInput = tokenSum(u.EstimatedInput, v.EstimatedInput)
	u.EstimatedOutput = tokenSum(u.EstimatedOutput, v.EstimatedOutput)
}
func (u TokenUsage) reported() bool {
	return u.Input != nil || u.Output != nil || u.Cached != nil || u.CacheWrite != nil || u.Reasoning != nil
}
func (u TokenUsage) available() bool {
	return u.reported() || u.EstimatedInput != nil || u.EstimatedOutput != nil
}

func parseTokenUsage(provider string, data []byte) TokenUsage {
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil {
		return TokenUsage{}
	}
	fields := raw
	if provider != "ollama" {
		fields = nil
		_ = json.Unmarshal(raw["usage"], &fields)
	}
	count := func(values map[string]json.RawMessage, name string) *int64 {
		var n *int64
		if json.Unmarshal(values[name], &n) != nil || n == nil || *n < 0 || *n > 1_000_000_000_000 {
			return nil
		}
		return n
	}
	detail := func(parent, name string) *int64 {
		var nested map[string]json.RawMessage
		if json.Unmarshal(fields[parent], &nested) != nil {
			return nil
		}
		return count(nested, name)
	}
	var u TokenUsage
	switch provider {
	case "ollama":
		u.Input, u.Output, u.Cached = count(fields, "prompt_eval_count"), count(fields, "eval_count"), count(fields, "prompt_eval_cached_count")
	case "anthropic":
		u.Input, u.Output = count(fields, "input_tokens"), count(fields, "output_tokens")
		u.Cached, u.CacheWrite = count(fields, "cache_read_input_tokens"), count(fields, "cache_creation_input_tokens")
		// Claude input_tokens excludes cache reads and writes. Other adapters'
		// input counts already include cached tokens.
		if u.Input != nil {
			u.Input = tokenSum(tokenSum(u.Input, u.Cached), u.CacheWrite)
		}
	case "openai-responses":
		u.Input, u.Output = count(fields, "input_tokens"), count(fields, "output_tokens")
		u.Cached, u.CacheWrite = detail("input_tokens_details", "cached_tokens"), detail("input_tokens_details", "cache_write_tokens")
		u.Reasoning = detail("output_tokens_details", "reasoning_tokens")
	case "openai", "vscode":
		u.Input, u.Output = count(fields, "prompt_tokens"), count(fields, "completion_tokens")
		u.Cached = detail("prompt_tokens_details", "cached_tokens")
		u.Reasoning = detail("completion_tokens_details", "reasoning_tokens")
	}
	if provider == "vscode" {
		var estimate map[string]json.RawMessage
		if json.Unmarshal(raw["liteagent_usage_estimate"], &estimate) == nil {
			u.EstimatedInput = count(estimate, "input_tokens")
			u.EstimatedOutput = count(estimate, "output_tokens")
		}
	}
	if u.Input != nil && u.Cached != nil && *u.Cached > *u.Input {
		u.Cached = nil
	}
	if u.Output != nil && u.Reasoning != nil && *u.Reasoning > *u.Output {
		u.Reasoning = nil
	}
	return u
}

type usageContextKey struct{}
type usageCapture struct{ usage TokenUsage }

// Capture reported usage and explicitly marked bridge estimates from one request.
// The bridge can preserve measured estimates even when a reply fails.
func captureUsage(ctx context.Context, provider string, data []byte, succeeded bool) {
	if capture, ok := ctx.Value(usageContextKey{}).(*usageCapture); ok && (succeeded || provider == "vscode") {
		usage := parseTokenUsage(provider, data)
		if !succeeded {
			usage = TokenUsage{EstimatedInput: usage.EstimatedInput, EstimatedOutput: usage.EstimatedOutput}
		}
		capture.usage = usage
	}
}

func (s *Store) modelRequestStarted(id string, projection modelRequestContext) error {
	return s.Update(func(st *State) error {
		for i := range st.Runs {
			if st.Runs[i].ID == id {
				r := &st.Runs[i]
				if r.Metrics == nil {
					r.Metrics = &RunMetrics{}
				}
				r.Metrics.Requests++
				r.Metrics.LastRequestAt = now()
				r.Metrics.LastUsage = TokenUsage{}
				r.Metrics.LastContext = &projection
				r.ContextLimit = projection.Capacity
				return nil
			}
		}
		return errors.New("task not found")
	})
}
func (s *Store) modelRequestFinished(id string, usage TokenUsage, elapsed time.Duration) error {
	return s.Update(func(st *State) error {
		for i := range st.Runs {
			if st.Runs[i].ID == id {
				m := st.Runs[i].Metrics
				if m == nil {
					return errors.New("model request was not recorded")
				}
				m.ModelTimeMS += max(0, elapsed.Milliseconds())
				m.LastUsage = usage
				if usage.reported() {
					m.UsageReports++
				}
				if usage.EstimatedInput != nil {
					m.EstimatedInputs++
				}
				if usage.EstimatedOutput != nil {
					m.EstimatedOutputs++
				}
				if usage.available() {
					m.Totals.add(usage)
				}
				return nil
			}
		}
		return errors.New("task not found")
	})
}

type conversationUsageSummary struct {
	Replies          int        `json:"replies"`
	UntrackedReplies int        `json:"replies_without_metrics"`
	Requests         int        `json:"requests"`
	UsageReports     int        `json:"usage_reports"`
	EstimatedInputs  int        `json:"estimated_inputs"`
	EstimatedOutputs int        `json:"estimated_outputs"`
	Totals           TokenUsage `json:"totals"`
}

func meteredReply(run Run, chatID string) bool {
	return run.ChatID == chatID && run.Origin != "command" && run.Origin != "reminder"
}

func collectConversationUsage(runs []Run, chatID string) (conversationUsageSummary, *Run) {
	var summary conversationUsageSummary
	var latest *Run
	for i := range runs {
		r := &runs[i]
		if !meteredReply(*r, chatID) {
			continue
		}
		if latest == nil {
			latest = r
		}
		summary.Replies++
		if r.Metrics == nil {
			summary.UntrackedReplies++
			continue
		}
		summary.Requests += r.Metrics.Requests
		summary.UsageReports += r.Metrics.UsageReports
		summary.EstimatedInputs += r.Metrics.EstimatedInputs
		summary.EstimatedOutputs += r.Metrics.EstimatedOutputs
		summary.Totals.add(r.Metrics.Totals)
	}
	return summary, latest
}

func usageToolDefinition() ToolDef {
	return tool("conversation_usage", "Read recorded model token usage and coverage for this conversation and one reply. With no run_id, show the latest finished reply. Counts include repeated context and tool rounds. Bridge estimates are separate from provider-reported counts. Current totals are a snapshot and can increase as this reply continues.", map[string]any{
		"run_id": stringProp("Reply ID in this conversation. Use the current run ID for usage so far in this reply."),
	})
}

func (a *App) conversationUsage(ctx context.Context, run Run, id string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	st := a.store.Snapshot()
	summary, _ := collectConversationUsage(st.Runs, run.ChatID)
	response := map[string]any{
		"session": summary,
		"note":    "VS Code estimates cover the submitted context and visible output. Missing counts are unknown. Billing and account quota are unavailable.",
	}
	for _, r := range st.Runs {
		if !meteredReply(r, run.ChatID) || (id == "" && r.Status == "running") || (id != "" && r.ID != id) {
			continue
		}
		response["reply"] = map[string]any{"id": r.ID, "status": r.Status, "metrics": r.Metrics}
		break
	}
	if id != "" && response["reply"] == nil {
		return "", errors.New("reply is not available in this conversation")
	}
	data, err := json.Marshal(response)
	return string(data), err
}
