package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
)

func correctionText(input bot.CallInput) string {
	if input.Correction {
		return strings.TrimSpace(input.Prompt)
	}
	for _, prefix := range []string{"correction:", "纠正：", "更正："} {
		if strings.HasPrefix(strings.ToLower(input.Prompt), prefix) {
			return strings.TrimSpace(input.Prompt[len(prefix):])
		}
	}
	return ""
}

func addCandidate(state *bot.State, call bot.CallRecord) {
	note := correctionText(call.Input)
	if note == "" {
		return
	}
	for _, item := range state.Experiences {
		if item.Scope == call.Scope && strings.EqualFold(item.Text, note) {
			return
		}
	}
	state.Experiences = append(state.Experiences, bot.ExperienceRecord{
		Scope: call.Scope,
		Experience: bot.Experience{ID: uuid.NewString(), Text: note, Source: "correction:" + call.ID,
			State: "candidate", Support: []string{}, Against: []string{}},
	})
}

// Adjacent Han characters provide searchable terms inside unspaced sentences.
func experienceSearchTerms(query string) []string {
	var terms []string
	var word []rune
	han := false
	flush := func() {
		if han && len(word) > 1 {
			for i := 1; i < len(word); i++ {
				terms = append(terms, string(word[i-1:i+1]))
			}
		} else if len(word) > 0 {
			terms = append(terms, string(word))
		}
		word = word[:0]
	}
	for _, r := range strings.ToLower(query) {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			flush()
			continue
		}
		isHan := unicode.Is(unicode.Han, r)
		if isHan != han {
			flush()
			han = isHan
		}
		word = append(word, r)
	}
	flush()
	return terms
}

func relevantExperience(records []bot.ExperienceRecord, scope bot.Scope, query string) []bot.Experience {
	result := make([]bot.Experience, 0)
	words := experienceSearchTerms(query)
	for _, record := range records {
		if record.Scope != scope {
			continue
		}
		haystack := strings.ToLower(record.Text)
		if len(words) == 0 || slices.ContainsFunc(words, func(word string) bool { return strings.Contains(haystack, word) }) {
			result = append(result, record.Experience)
		}
	}
	return result
}

func (s *Service) ListExperience(ctx context.Context, workspaceID, botID, sourceSessionID, query string) ([]bot.Experience, []string, string, error) {
	scope, _, err := s.Agent.Scope(ctx, workspaceID, sourceSessionID)
	if err != nil {
		return nil, nil, "", err
	}
	state, err := s.Store.ReadBotState(ctx, botID)
	if err != nil {
		return nil, nil, "", err
	}
	external, unavailable, home := s.externalExperience(state, scope)
	result := relevantExperience(mergeExperience(state.Experiences, external), scope, query)
	if state.Definition.PersonalAgentConfig != "" && scope.Kind == "independent" {
		notes, err := searchPersonalAgent(ctx, state.Definition.PersonalAgentConfig, scope, query)
		if err != nil {
			unavailable = append(unavailable, "PersonalAgent")
		} else {
			for _, note := range notes {
				result = append(result, note.Experience)
			}
		}
	}
	return result, unavailable, home, nil
}

func (s *Service) ChangeExperience(ctx context.Context, workspaceID, botID, sourceSessionID, id, action, evidence string) (bot.Experience, error) {
	scope, _, err := s.Agent.Scope(ctx, workspaceID, sourceSessionID)
	if err != nil {
		return bot.Experience{}, err
	}
	evidence = strings.TrimSpace(evidence)
	state, err := s.Store.ReadBotState(ctx, botID)
	if err != nil {
		return bot.Experience{}, err
	}
	external, _, _ := s.externalExperience(state, scope)
	var changed bot.Experience
	err = s.Store.MutateBotState(ctx, botID, func(current *bot.State) error {
		if current.Definition.Revision != state.Definition.Revision {
			return bot.ErrConflict
		}
		state := current
		index := slices.IndexFunc(state.Experiences, func(item bot.ExperienceRecord) bool {
			return item.Scope == scope && item.ID == id
		})
		if index < 0 {
			match := slices.IndexFunc(external, func(item bot.ExperienceRecord) bool { return item.ID == id })
			if match < 0 || external[match].Source == "PersonalAgent" {
				return bot.ErrMissing
			}
			state.Experiences = append(state.Experiences, external[match])
			index = len(state.Experiences) - 1
		}
		item := &state.Experiences[index]
		if item.State == "withdrawn" {
			changed = item.Experience
			return nil
		}
		switch action {
		case "withdraw":
			if hasRunningCalls(state.Calls) {
				return fmt.Errorf("%w: wait for the running call before withdrawing experience", bot.ErrConflict)
			}
			item.State = "withdrawn"
			state.ContextEpoch++
		case "support", "against":
			if evidence == "" || len(evidence) > 4000 {
				return fmt.Errorf("%w: a bounded evidence statement is required", bot.ErrInvalid)
			}
			if slices.Contains(item.Support, evidence) || slices.Contains(item.Against, evidence) {
				changed = item.Experience
				return nil
			}
			if action == "support" {
				item.Support = append(item.Support, evidence)
			} else {
				if hasRunningCalls(state.Calls) {
					return fmt.Errorf("%w: wait for the running call before contesting experience", bot.ErrConflict)
				}
				item.Against = append(item.Against, evidence)
				state.ContextEpoch++
			}
			if len(item.Support) > 0 && len(item.Against) == 0 {
				item.State = "verified"
			} else {
				item.State = "candidate"
			}
		default:
			return bot.ErrInvalid
		}
		changed = item.Experience
		return nil
	})
	return changed, err
}

// PersonalAgent exports are opt-in read-only snapshots. Workspace and
// discussion scope are exact, and source revisions are not treated as local
// verification evidence.
func readPersonalAgent(file string, scope bot.Scope) ([]bot.ExperienceRecord, error) {
	input, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, bot.ErrUnavailable
	}
	var export struct {
		Version int
		Records []struct {
			ID       string
			Revision string
			Scope    bot.Scope
			Text     string
			Support  []string
			Against  []string
		}
	}
	if err := json.NewDecoder(io.LimitReader(input, 1<<20)).Decode(&export); err != nil || export.Version != 1 {
		return nil, bot.ErrUnavailable
	}
	seen := make(map[[2]string]bool)
	var result []bot.ExperienceRecord
	for _, item := range export.Records {
		key := [2]string{item.ID, item.Revision}
		if item.Scope != scope || item.ID == "" || item.Revision == "" || seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, bot.ExperienceRecord{Scope: scope, Experience: bot.Experience{
			ID: "personalagent:" + item.ID + ":" + item.Revision, Source: "PersonalAgent", Text: item.Text,
			State: "candidate", Support: append([]string{}, item.Support...), Against: append([]string{}, item.Against...),
		}})
	}
	return result, nil
}
