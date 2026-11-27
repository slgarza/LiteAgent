package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	maxMemoryNotes = 12
	maxMemoryBytes = 400
)

// Pending notes keep their source and do not enter model context until approved.
type MemoryNote struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	Pending bool   `json:"pending,omitempty"`
	ChatID  string `json:"chat_id,omitempty"`
	RunID   string `json:"run_id,omitempty"`
}

func memoryToolDefinition() ToolDef {
	return tool("memory_propose", "Propose one brief fact, preference, or lesson for future chats when the user asks you to remember it. Use what the user said or confirmed. A proposal waits for the user to approve it with /memory approve. Keep passwords, API keys and other secrets out of the note. Use a skill for reusable multi-step procedures.", map[string]any{
		"text": stringProp("One concise line grounded in the user's messages"),
	}, "text")
}

func interactiveMemory(st State, origin string) []string {
	if origin != "user" {
		return nil
	}
	var notes []string
	for _, note := range st.Memory {
		if !note.Pending {
			notes = append(notes, note.Text)
		}
	}
	return notes
}

func newMemoryNote(text string) (MemoryNote, error) {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" || len(text) > maxMemoryBytes {
		return MemoryNote{}, fmt.Errorf("write a short note of 1–%d bytes", maxMemoryBytes)
	}
	return MemoryNote{ID: newID(), Text: text}, nil
}

func rememberNote(st *State, note MemoryNote) error {
	contains := func(secret string) bool { return secret != "" && strings.Contains(note.Text, secret) }
	for _, connection := range st.Connections {
		if contains(connection.APIKey) {
			return errors.New("a memory note contains a saved credential")
		}
	}
	for _, server := range st.MCPServers {
		if contains(server.Token) {
			return errors.New("a memory note contains a saved credential")
		}
	}
	if contains(st.Config.APIKey) {
		return errors.New("a memory note contains a saved credential")
	}
	count := 0
	for _, existing := range st.Memory {
		if existing.Pending == note.Pending {
			count++
		}
		if strings.EqualFold(existing.Text, note.Text) {
			return errors.New("this note already exists in /memory list or /memory pending")
		}
	}
	if count >= maxMemoryNotes {
		return errors.New("memory is full. Review pending notes or forget an old note")
	}
	st.Memory = append(st.Memory, note)
	return nil
}

func (a *App) proposeMemory(ctx context.Context, run Run, text string) (string, error) {
	if run.Origin != "user" {
		return "", errors.New("memory proposals require an interactive chat")
	}
	note, err := newMemoryNote(text)
	if err != nil {
		return "", err
	}
	note.Pending, note.ChatID, note.RunID = true, run.ChatID, run.ID
	if err := a.store.Update(func(st *State) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, existing := range st.Memory {
			if existing.Pending && existing.RunID == run.ID {
				return errors.New("this reply already proposed a memory note")
			}
		}
		for _, source := range st.Runs {
			if source.ID == run.ID && source.ChatID == run.ChatID && source.Origin == "user" && source.Status == "running" {
				return rememberNote(st, note)
			}
		}
		return errors.New("the source reply is no longer running")
	}); err != nil {
		return "", err
	}
	result, err := json.Marshal(map[string]string{
		"status": "pending", "id": note.ID,
		"review_command": "/memory pending", "approval_command": "/memory approve " + note.ID,
	})
	return string(result), err
}

const memoryHelp = "**Memory**\n\n" +
	"- `/memory add TEXT` — save a short fact or preference for future chats\n" +
	"- `/memory list` — review saved notes\n" +
	"- `/memory pending` — review notes the agent proposed\n" +
	"- `/memory approve ID` or `/memory reject ID` — decide on a proposal\n" +
	"- `/memory forget ID` — remove a note from future model context\n\n" +
	"Saved notes apply to future interactive chats, even after a context reset. A model proposal needs approval before it is used."

func memoryList(st State, pending bool) string {
	var lines []string
	for _, note := range st.Memory {
		if note.Pending != pending {
			continue
		}
		// An indented code block keeps the note's single line inert in the chat.
		line := "`" + note.ID + "`"
		if pending {
			line += " · source reply `" + note.RunID + "`"
		}
		lines = append(lines, line+"\n\n    "+note.Text)
	}
	if len(lines) == 0 {
		if pending {
			return "No memory proposals to review."
		}
		return "No saved memory notes. Use `/memory add TEXT` or ask me to remember a preference."
	}
	if pending {
		lines = append(lines, "Use `/memory approve ID` or `/memory reject ID` after reviewing a note.")
	}
	return strings.Join(lines, "\n\n")
}

func (a *App) memoryCommand(chatID, visible, argument string) (Run, error) {
	action, value := splitCommand(argument)
	var claim func(*State) error
	reply := memoryHelp
	switch action {
	case "list", "pending":
		reply = memoryList(a.store.Snapshot(), action == "pending")
	case "add":
		note, err := newMemoryNote(value)
		if err != nil {
			return Run{}, err
		}
		// Keep the note itself out of the command echo.
		visible = "/memory add [note]"
		reply = "Saved memory note `" + note.ID + "` for future interactive chats."
		claim = func(st *State) error { return rememberNote(st, note) }
	case "approve", "reject", "forget":
		replies := map[string]string{
			"approve": "Approved the note for future interactive chats.",
			"reject":  "Discarded the memory proposal.",
			"forget":  "Removed the note from future memory context. Saved chat messages are preserved.",
		}
		reply = replies[action]
		claim = func(st *State) error {
			for i, note := range st.Memory {
				if note.ID != value || note.Pending != (action != "forget") {
					continue
				}
				if action == "approve" && a.deletingChats[note.ChatID] {
					return errors.New("the source conversation is being deleted")
				}
				st.Memory = slices.Delete(st.Memory, i, i+1)
				if action == "approve" {
					note.Pending = false
					return rememberNote(st, note)
				}
				return nil
			}
			return errors.New("memory note not found. Use /memory list or /memory pending")
		}
	}
	return a.recordReply(chatID, visible, reply, "command", claim)
}
