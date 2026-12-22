package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/tutti-os/tutti/packages/agent/daemon/providerregistry"
	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
)

func (s *Service) ListTriggers(ctx context.Context, workspaceID, botID string) ([]bot.Trigger, error) {
	state, err := s.Store.ReadBotState(ctx, botID)
	if err != nil {
		return nil, err
	}
	result := make([]bot.Trigger, 0)
	for _, record := range state.Triggers {
		if record.WorkspaceID == workspaceID {
			result = append(result, record.Trigger)
		}
	}
	return result, nil
}

func (s *Service) SaveTrigger(ctx context.Context, workspaceID, botID string, trigger bot.Trigger) (bot.Trigger, error) {
	trigger.Prompt = strings.TrimSpace(trigger.Prompt)
	trigger.NextAt = nil
	trigger.SuspensionReason = ""
	if trigger.Prompt == "" || len(trigger.Prompt) > maxPromptBytes {
		return bot.Trigger{}, bot.ErrInvalid
	}
	switch trigger.Kind {
	case "interval":
		if trigger.EveryMinutes < 1 || trigger.EveryMinutes > 60*24*30 {
			return bot.Trigger{}, fmt.Errorf("%w: interval must be between 1 minute and 30 days", bot.ErrInvalid)
		}
		if trigger.Enabled {
			next := time.Now().UTC().Add(time.Duration(trigger.EveryMinutes) * time.Minute)
			trigger.NextAt = &next
		}
	case "turn-completed":
		if trigger.SourceSessionID == "" {
			return bot.Trigger{}, fmt.Errorf("%w: an event trigger requires an exact source session", bot.ErrInvalid)
		}
	default:
		return bot.Trigger{}, bot.ErrInvalid
	}
	snapshot, err := s.Store.ReadBotState(ctx, botID)
	if err != nil {
		return bot.Trigger{}, err
	}
	if trigger.Enabled || trigger.AllowFullAccess {
		_, source, err := s.Agent.Scope(ctx, workspaceID, trigger.SourceSessionID)
		if err != nil {
			return bot.Trigger{}, err
		}
		target, err := s.Agent.ResolveTarget(ctx, workspaceID, snapshot.Definition.AgentTargetID)
		if err != nil {
			return bot.Trigger{}, err
		}
		if _, _, err := resolveCallPermission(triggerInput(trigger), snapshot.Definition.Permission, source, providerregistry.BotPolicy(target.Provider)); err != nil {
			return bot.Trigger{}, err
		}
	}
	err = s.Store.MutateBotState(ctx, botID, func(state *bot.State) error {
		if state.Definition.ID == "" {
			return bot.ErrMissing
		}
		if state.Definition.Revision != snapshot.Definition.Revision {
			return bot.ErrConflict
		}
		record := bot.TriggerRecord{Trigger: trigger, WorkspaceID: workspaceID}
		if trigger.AllowFullAccess {
			record.AuthorizedRevision = state.Definition.Revision
		}
		if trigger.ID == "" {
			trigger.ID = uuid.NewString()
			record.Trigger = trigger
			state.Triggers = append(state.Triggers, record)
			return nil
		}
		index := findTrigger(state, workspaceID, trigger.ID)
		if index < 0 {
			return bot.ErrMissing
		}
		state.Triggers[index] = record
		return nil
	})
	return trigger, err
}

func triggerInput(trigger bot.Trigger) bot.CallInput {
	input := bot.CallInput{Prompt: trigger.Prompt, SourceSessionID: trigger.SourceSessionID}
	if trigger.AllowFullAccess {
		input.Permission = providerregistry.BotFullAccess
	}
	return input
}

func (s *Service) DeleteTrigger(ctx context.Context, workspaceID, botID, triggerID string) error {
	return s.Store.MutateBotState(ctx, botID, func(state *bot.State) error {
		index := findTrigger(state, workspaceID, triggerID)
		if index < 0 {
			return bot.ErrMissing
		}
		state.Triggers = slices.Delete(state.Triggers, index, index+1)
		return nil
	})
}

func findTrigger(state *bot.State, workspaceID, triggerID string) int {
	return slices.IndexFunc(state.Triggers, func(record bot.TriggerRecord) bool {
		return record.WorkspaceID == workspaceID && record.ID == triggerID
	})
}

func (s *Service) Schedule() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-ticker.C:
			s.dispatchTriggers(s.ctx, now, "", "", "")
		}
	}
}

func (s *Service) TurnCompleted(workspaceID, sourceSessionID, turnID string) {
	if turnID != "" {
		go s.dispatchTriggers(s.ctx, time.Now(), workspaceID, sourceSessionID, turnID)
	}
}

func (s *Service) dispatchTriggers(ctx context.Context, now time.Time, workspaceID, sourceSessionID, turnID string) {
	states, err := s.Store.ListBotStates(ctx)
	if err != nil {
		slog.Warn("reading Bot triggers", "error", err)
		return
	}
	for _, state := range states {
		for _, rule := range state.Triggers {
			if !rule.Enabled {
				continue
			}
			var occurrence string
			switch {
			case turnID == "" && rule.Kind == "interval" && rule.NextAt != nil && !rule.NextAt.After(now):
				occurrence = rule.NextAt.UTC().Format(time.RFC3339Nano)
			case turnID != "" && rule.Kind == "turn-completed" && rule.WorkspaceID == workspaceID && rule.SourceSessionID == sourceSessionID:
				occurrence = turnID
			default:
				continue
			}
			input := triggerInput(rule.Trigger)
			input.ID = "trigger:" + rule.ID + ":" + occurrence
			_, err := s.start(ctx, rule.WorkspaceID, state.Definition.ID, input, &rule)
			if errors.Is(err, bot.ErrInvalid) || errors.Is(err, bot.ErrMissing) {
				err = s.Store.MutateBotState(ctx, state.Definition.ID, func(current *bot.State) error {
					index := findTrigger(current, rule.WorkspaceID, rule.ID)
					if index >= 0 && current.Definition.Revision == state.Definition.Revision &&
						sameTrigger(current.Triggers[index], rule) {
						suspendTrigger(&current.Triggers[index], "configuration-invalid")
					}
					return nil
				})
			}
			if err != nil && !errors.Is(err, bot.ErrConflict) && !errors.Is(err, bot.ErrMissing) {
				slog.Warn("dispatching Bot trigger", "rule", rule.ID, "error", err)
			}
		}
	}
}

func suspendTrigger(record *bot.TriggerRecord, reason string) {
	record.Enabled = false
	record.NextAt = nil
	record.AllowFullAccess = false
	record.AuthorizedRevision = 0
	record.SuspensionReason = reason
}

func claimTrigger(state *bot.State, trigger *bot.TriggerRecord) error {
	index := findTrigger(state, trigger.WorkspaceID, trigger.ID)
	if index < 0 || !sameTrigger(state.Triggers[index], *trigger) {
		return bot.ErrConflict
	}
	if trigger.Kind == "interval" {
		next := time.Now().UTC().Add(time.Duration(trigger.EveryMinutes) * time.Minute)
		state.Triggers[index].NextAt = &next
	}
	return nil
}

func sameTrigger(current, expected bot.TriggerRecord) bool {
	a, b := current.NextAt, expected.NextAt
	current.NextAt, expected.NextAt = nil, nil
	return current == expected && ((a == nil && b == nil) || (a != nil && b != nil && a.Equal(*b)))
}
