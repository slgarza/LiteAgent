package app

import (
	"context"
	"encoding/json"
	"time"
	"unicode/utf8"
)

type contextLimits struct {
	Window int
	Input  int
}

// Providers can report a total window, an input-only limit, or both.
type contextMetadata struct {
	Length json.RawMessage `json:"context_length"`
	Window json.RawMessage `json:"max_model_len"`
	Input  json.RawMessage `json:"max_input_tokens"`
}

func contextTokenCount(raw json.RawMessage) int {
	var n int
	if json.Unmarshal(raw, &n) != nil || n < 1 || n > 1<<30 {
		return 0
	}
	return n
}

func smallerLimit(first, second int) int {
	if first == 0 {
		return second
	}
	if second == 0 {
		return first
	}
	return min(first, second)
}

func (m contextMetadata) limits() contextLimits {
	return contextLimits{
		Window: smallerLimit(contextTokenCount(m.Length), contextTokenCount(m.Window)),
		Input:  contextTokenCount(m.Input),
	}
}

// Keep the capacity and actual sent history with the last inference request.
// Input sizing is an estimate used before the provider's tokenizer runs.
type modelRequestContext struct {
	Capacity       int    `json:"capacity,omitempty"`
	CapacityKind   string `json:"capacity_kind,omitempty"`
	InputBudget    int    `json:"input_budget,omitempty"`
	EstimatedInput int    `json:"estimated_input"`
	HistoryTurns   int    `json:"history_turns"`
	HistoryBytes   int    `json:"history_bytes"`
	TrimmedTurns   int    `json:"trimmed_turns,omitempty"`
	CompactedTools int    `json:"compacted_tools,omitempty"`
}

func requestContext(c Config, limits contextLimits) modelRequestContext {
	source := "reported window"
	if c.Provider == "ollama" && (limits.Window == 0 || c.contextTokens() <= limits.Window) {
		limits.Window = c.contextTokens()
		source = "configured window"
	}
	out := modelRequestContext{Capacity: limits.Window, CapacityKind: source}
	if limits.Window > 0 {
		output := c.MaxTokens
		if output == 0 {
			output = min(4096, max(256, limits.Window/8))
		}
		out.InputBudget = max(1, limits.Window-output-max(64, limits.Window/20))
	}
	if limits.Input > 0 {
		inputBudget := max(1, limits.Input-max(64, limits.Input/20))
		if out.InputBudget == 0 || inputBudget < out.InputBudget {
			out.Capacity, out.CapacityKind, out.InputBudget = limits.Input, "reported input limit", inputBudget
		}
	}
	if out.Capacity == 0 {
		out.CapacityKind = ""
	}
	return out
}

// Only the worker may probe missing metadata, and only when there is substantial
// removable context. Reasoning discovery already checks the selected model in the UI.
func (a *App) modelContext(ctx context.Context, c Config, probe bool) contextLimits {
	a.reasoningMu.Lock()
	matches := a.reasoningKey == reasoningKey(c)
	limits, checked := a.reasoningInfo.context, a.reasoningChecked
	a.reasoningMu.Unlock()
	if matches && (!probe || time.Since(checked) < 5*time.Minute) {
		return limits
	}
	if probe {
		return a.refreshReasoning(ctx, c, 2*time.Second).context
	}
	return contextLimits{}
}

func estimatedTextTokens(size int) int {
	return (size + 2) / 3
}

func estimateMessage(m Message) int {
	if len(m.Blocks) > 0 {
		raw, _ := json.Marshal(m.Blocks)
		return estimatedTextTokens(len(raw)) + 8
	}
	size := len(m.Content) + len(m.Thinking) + len(m.ReasoningContent) + len(m.Reasoning) + len(m.ToolName) + len(m.ToolCallID)
	for _, tc := range m.ToolCalls {
		size += len(tc.ID) + len(tc.Function.Name) + len(tc.Function.Arguments) + 32
	}
	return estimatedTextTokens(size) + 8
}

func messageBytes(messages []Message) int {
	size := 0
	for _, m := range messages {
		size += len(m.Content)
	}
	return size
}

// Only saved pairs before the current request can be dropped. The live tool loop
// keeps all assistant calls, tool result envelopes, reasoning blocks and steering.
func projectContext(messages []Message, current int, defs []ToolDef, projection modelRequestContext) ([]Message, modelRequestContext) {
	tools, _ := json.Marshal(defs)
	projection.EstimatedInput = estimatedTextTokens(len(tools)) + 16
	for _, m := range messages {
		projection.EstimatedInput += estimateMessage(m)
	}
	overBudget := func() bool {
		return projection.InputBudget > 0 && projection.EstimatedInput > projection.InputBudget
	}
	first := 1
	for first < current && overBudget() {
		projection.EstimatedInput -= estimateMessage(messages[first]) + estimateMessage(messages[first+1])
		first += 2
	}
	projection.TrimmedTurns = (first - 1) / 2
	projection.HistoryTurns = (current - first) / 2
	projection.HistoryBytes = messageBytes(messages[first:current])
	if first > 1 {
		messages = append(messages[:1], messages[first:]...)
		current -= first - 1
	}
	for i := current + 1; i < len(messages) && overBudget(); i++ {
		m := &messages[i]
		if m.Role != "tool" || len(m.Content) < 350 {
			continue
		}
		before := estimateMessage(*m)
		overage := projection.EstimatedInput - projection.InputBudget
		target := max(240, utf8.RuneCountInString(m.Content)-overage*3-120)
		content := toolResultExcerpt(*m, target)
		if len(content) < len(m.Content) {
			m.Content = content
			projection.CompactedTools++
			projection.EstimatedInput -= before - estimateMessage(*m)
		}
	}
	return messages, projection
}
