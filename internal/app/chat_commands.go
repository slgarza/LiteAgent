package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"
)

func splitCommand(text string) (string, string) {
	text = strings.TrimSpace(text)
	i := strings.IndexFunc(text, unicode.IsSpace)
	if i < 0 {
		return strings.ToLower(text), ""
	}
	return strings.ToLower(text[:i]), strings.TrimSpace(text[i:])
}

func (a *App) resetChat(chatID, message string) (Run, error) {
	run := Run{ID: newID(), ChatID: chatID, Task: message, Result: "Context reset. Saved messages, skills, schedules and approved memory are preserved.", Origin: "command", Status: "completed", CreatedAt: now(), FinishedAt: now(), Events: []Event{}, SkillIDs: []string{}}
	return a.recordRun(run, func(st *State) error {
		for i := range st.Chats {
			if st.Chats[i].ID == chatID {
				st.Chats[i].ContextResetID = run.ID
				return nil
			}
		}
		// A fresh chat has no earlier context to reset.
		return nil
	})
}

func (a *App) cronCommand(chatID, visible, argument string) (Run, error) {
	action, rest := splitCommand(argument)
	reply := ""
	switch action {
	case "list":
		reply = scheduleSummary(a.store.Snapshot().Schedules)
	case "add":
		var s Schedule
		d := json.NewDecoder(strings.NewReader(rest))
		d.DisallowUnknownFields()
		if err := d.Decode(&s); err != nil {
			reply = "Use /procedures add with a JSON definition. " + err.Error()
			break
		}
		var extra any
		if err := d.Decode(&extra); err != io.EOF {
			reply = "Use one JSON definition only."
			break
		}
		exists := false
		for _, chat := range a.store.Snapshot().Chats {
			if chat.ID == chatID {
				exists = true
				break
			}
		}
		targetChat := chatID
		if !exists {
			targetChat = ""
		}
		// Do not trust caller supplied execution metadata.
		created, err := a.createSchedule(Schedule{RequestID: a.requestID, ChatID: targetChat, Title: s.Title, Kind: s.Kind, Repeat: s.Repeat, Time: s.Time, Date: s.Date, Cron: s.Cron, Timezone: s.Timezone, SkillID: s.SkillID, Task: s.Task, Steps: s.Steps, Enabled: true})
		if err != nil {
			reply = err.Error()
		} else {
			reply = scheduleSummary([]Schedule{created})
			chatID = created.ChatID
		}
	case "pause", "resume", "delete":
		if err := a.updateSchedule(rest, action); err != nil {
			reply = err.Error()
		} else {
			reply = "Procedure updated."
		}
	case "run":
		if a.active != "" {
			reply = "Wait for the current execution or use /stop."
			break
		}
		for _, s := range a.store.Snapshot().Schedules {
			if s.ID == rest {
				return a.launchSchedule(s, time.Now(), false)
			}
		}
		reply = "Procedure not found."
	case "history":
		reply = "**Recent procedure executions**\n\n"
		count := 0
		for _, r := range a.store.Snapshot().Runs {
			if r.ScheduleID == "" || rest != "" && r.ScheduleID != rest {
				continue
			}
			reply += fmt.Sprintf("- `%s` · %s · %s · run `%s`\n", r.ScheduleID, r.CreatedAt, r.Status, r.ID)
			count++
			if count == 20 {
				break
			}
		}
		if count == 0 {
			reply += "No executions yet."
		}
	case "next":
		fields := strings.Fields(rest)
		zone := a.store.Snapshot().Config.Timezone
		if len(fields) == 6 {
			zone = fields[5]
			fields = fields[:5]
		}
		schedule := Schedule{Repeat: "cron", Cron: strings.Join(fields, " "), Timezone: zone}
		current := time.Now()
		reply = "**Next occurrences** (" + zone + ")\n\n"
		for i := 0; i < 5; i++ {
			next, err := nextOccurrence(schedule, current)
			if err != nil {
				reply = err.Error()
				break
			}
			loc, _ := time.LoadLocation(zone)
			reply += "- " + next.In(loc).Format("2006-01-02 Mon 15:04 MST -07:00") + "\n"
			current = next
		}
	default:
		reply = "**Procedure commands**\n\n- `/procedures` — list procedures and reminders\n- `/procedures add {\"title\":\"Review figures\",\"kind\":\"procedure\",\"repeat\":\"manual\",\"steps\":[{\"task\":\"Check the totals\"},{\"task\":\"Summarize the results\"}]}`\n- `/procedures run ID`\n- `/procedures pause ID`, `/procedures resume ID`, `/procedures delete ID`\n- `/procedures history ID`\n- `/cron next 0 14 * * 1-5 America/Mexico_City`\n\nSet repeat to manual, cron, daily (time), or once (time and date). A procedure step accepts task, skill_id, connection_id, and model. Failed scheduled executions pause their schedule. The /cron commands also work."
	}
	return a.recordReply(chatID, visible, reply, "command", nil)
}

func chatContext(st State, chatID string) []Message {
	resetID := ""
	for _, c := range st.Chats {
		if c.ID == chatID {
			resetID = c.ContextResetID
			break
		}
	}
	return boundedConversationContext(st.Runs, chatID, resetID, st.Config.historyTurns())
}

// Fail before doing work if the service is shutting down.
func (a *App) available() error {
	if a.root.Err() != nil {
		return errors.New("LiteAgent is shutting down")
	}
	return nil
}
