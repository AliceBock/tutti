package bot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
	"gopkg.in/yaml.v3"
)

func (s *Service) externalExperience(state bot.State, scope bot.Scope) ([]bot.ExperienceRecord, []string, string) {
	records := make([]bot.ExperienceRecord, 0)
	unavailable := make([]string, 0)
	if scope.Kind == "independent" {
		names := make([]string, 0)
		for name := range state.ImportedFiles {
			if name == "MEMORY.md" || strings.HasPrefix(name, "memory/") {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		for _, name := range names {
			records = append(records, externalRecord(scope, "Orca", name, state.ImportedFiles[name]))
		}
	}
	if state.Definition.PersonalAgentFile != "" {
		external, err := readPersonalAgent(state.Definition.PersonalAgentFile, scope)
		if err != nil {
			unavailable = append(unavailable, "PersonalAgent")
		} else {
			records = append(records, external...)
		}
	}
	home := ""
	if state.Definition.HermesMemory {
		if s.MemoryStateDir == "" {
			unavailable = append(unavailable, "Hermes")
		} else {
			key, _ := json.Marshal([]any{state.Definition.ID, state.Definition.Revision, scope})
			scopeKey := digest(string(key))
			home = filepath.Join(s.MemoryStateDir, hermesMemoryDirectory, scopeKey)
			notes, err := readHermesMemory(s.MemoryStateDir, scopeKey, scope)
			if err != nil {
				unavailable = append(unavailable, "Hermes")
			} else {
				records = append(records, notes...)
			}
		}
	}
	return records, unavailable, home
}

func externalRecord(scope bot.Scope, source, revision, content string) bot.ExperienceRecord {
	return bot.ExperienceRecord{Scope: scope, Experience: bot.Experience{
		ID:   source + ":" + digest(revision+"\x00"+content),
		Text: content, Source: source, State: "candidate", Support: []string{}, Against: []string{},
	}}
}

func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

var hermesMemoryDirectory = filepath.Join("bots", "hermes")

func readHermesMemory(stateDir, scopeKey string, scope bot.Scope) ([]bot.ExperienceRecord, error) {
	// The configured state directory can be relocated by the user. Below
	// that boundary, each component must be a real directory in this scope.
	state, err := os.OpenRoot(stateDir)
	if err != nil {
		return nil, err
	}
	defer state.Close()
	bots, err := openHermesDirectory(state, "bots")
	if err != nil {
		return nil, err
	}
	defer bots.Close()
	hermes, err := openHermesDirectory(bots, "hermes")
	if err != nil {
		return nil, err
	}
	defer hermes.Close()
	root, err := openHermesDirectory(hermes, scopeKey)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if config, err := readHermesConfig(root); err == nil {
		var settings struct {
			Memory  struct{ Provider string }
			Plugins map[string]any
		}
		if len(config) > 64*1024 || yaml.Unmarshal(config, &settings) != nil ||
			strings.TrimSpace(settings.Memory.Provider) != "" || len(settings.Plugins) > 0 {
			return nil, fmt.Errorf("%w: Hermes external memory and plugins must be disabled for this scope", bot.ErrUnavailable)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	memories, err := openHermesDirectory(root, "memories")
	if err != nil {
		return nil, err
	}
	defer memories.Close()
	file, err := memories.Open("MEMORY.md")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 32*1024 {
		return nil, bot.ErrUnavailable
	}
	payload, err := io.ReadAll(io.LimitReader(file, 32*1024))
	if err != nil {
		return nil, err
	}
	var result []bot.ExperienceRecord
	for _, entry := range strings.Split(string(payload), "§") {
		if entry = strings.TrimSpace(entry); entry != "" {
			result = append(result, externalRecord(scope, "Hermes", "MEMORY.md", entry))
		}
	}
	return result, nil
}

func readHermesConfig(root *os.Root) ([]byte, error) {
	file, err := root.Open("config.yaml")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64*1024 {
		return nil, bot.ErrUnavailable
	}
	return io.ReadAll(io.LimitReader(file, 64*1024))
}

func openHermesDirectory(parent *os.Root, name string) (*os.Root, error) {
	entry, err := parent.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !entry.IsDir() || entry.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, bot.ErrUnavailable
	}
	dir, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	current, err := dir.Stat(".")
	if err != nil || !os.SameFile(entry, current) {
		dir.Close()
		return nil, bot.ErrUnavailable
	}
	return dir, nil
}

func mergeExperience(local, external []bot.ExperienceRecord) []bot.ExperienceRecord {
	result := append([]bot.ExperienceRecord{}, local...)
	seen := make(map[string]bool, len(local)+len(external))
	for _, item := range local {
		seen[item.ID] = true
	}
	for _, item := range external {
		if !seen[item.ID] && strings.TrimSpace(item.Text) != "" {
			result = append(result, item)
			seen[item.ID] = true
		}
	}
	return result
}
