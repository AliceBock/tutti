package bot

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/tutti-os/tutti/packages/agent/daemon/providerregistry"
	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
)

const maxOrcaBytes = 512 * 1024

func prepareDefinition(def *bot.Definition, template string, files map[string]string) (map[string]string, error) {
	switch template {
	case "":
	case "reviewer":
		if def.Role == "" {
			def.Role = "Review proposals and changes"
		}
		if def.Instructions == "" {
			def.Instructions = "Review the requested material. Identify concrete risks, cite evidence, and state unresolved questions."
		}
	case "researcher":
		if def.Role == "" {
			def.Role = "Synthesize research evidence"
		}
		if def.Instructions == "" {
			def.Instructions = "Separate observations, interpretation, and open questions. Preserve provenance for each claim."
		}
	default:
		return nil, fmt.Errorf("%w: unknown Bot template", bot.ErrInvalid)
	}
	if files != nil {
		if template != "" {
			return nil, fmt.Errorf("%w: choose a template or an Orca import", bot.ErrInvalid)
		}
		if err := importOrca(def, files); err != nil {
			return nil, err
		}
	}
	if def.Permission == "" {
		def.Permission = providerregistry.BotReadOnly
	}
	if def.Name == "" || strings.ContainsAny(def.Name, "\"\r\n") || def.AgentTargetID == "" || len(def.Name) > 100 || len(def.Avatar) > 128 ||
		len(def.Role) > 2000 || len(def.Instructions) > 32000 ||
		permissionRank(def.Permission) == 0 {
		return nil, fmt.Errorf("%w: a Bot requires a name, an Agent target, and a supported permission ceiling", bot.ErrInvalid)
	}
	for _, choice := range []*string{&def.Model, &def.ReasoningEffort, &def.Speed} {
		*choice = strings.TrimSpace(*choice)
		if len(*choice) > 512 || strings.ContainsRune(*choice, '\x00') {
			return nil, fmt.Errorf("%w: invalid Bot launch choice", bot.ErrInvalid)
		}
	}
	if def.PersonalAgentFile != "" && !filepath.IsAbs(def.PersonalAgentFile) {
		return nil, fmt.Errorf("%w: PersonalAgent requires an absolute path to a local export", bot.ErrInvalid)
	}
	if def.PersonalAgentConfig != "" && (!filepath.IsAbs(def.PersonalAgentConfig) || filepath.Base(filepath.Dir(def.PersonalAgentConfig)) != "config") {
		return nil, fmt.Errorf("%w: select the absolute config file inside the PersonalAgent config directory", bot.ErrInvalid)
	}
	if def.PersonalAgentFile != "" && def.PersonalAgentConfig != "" {
		return nil, fmt.Errorf("%w: select one PersonalAgent source", bot.ErrInvalid)
	}
	return files, nil
}

func importOrca(def *bot.Definition, files map[string]string) error {
	var metadata struct {
		Name      string `json:"name"`
		Agent     string `json:"agent"`
		Model     string `json:"model"`
		Reasoning string `json:"reasoningEffort"`
		Launch    *struct {
			Model   string            `json:"model"`
			Options map[string]string `json:"options"`
		} `json:"launch"`
		Avatar json.RawMessage `json:"avatar"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(files["bot.json"], "\ufeff")), &metadata); err != nil || metadata.Name == "" {
		return fmt.Errorf("%w: select an Orca Bot directory containing a valid bot.json", bot.ErrInvalid)
	}
	total := 0
	for name, value := range files {
		total += len(value)
		allowed := name == "bot.json" || name == "SOUL.md" || name == "MEMORY.md" ||
			(strings.HasPrefix(name, "memory/") || strings.HasPrefix(name, "skills/"))
		if !allowed || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00") || total > maxOrcaBytes || len(files) > 128 {
			return fmt.Errorf("%w: invalid Orca file set or import exceeds 512 KiB", bot.ErrInvalid)
		}
	}
	if def.Name == "" {
		def.Name = strings.TrimSpace(metadata.Name)
	}
	if def.Avatar == "" {
		_ = json.Unmarshal(metadata.Avatar, &def.Avatar)
	}
	if def.AgentTargetID == "" {
		var err error
		def.AgentTargetID, err = orcaRuntimeID(metadata.Agent)
		if err != nil {
			return err
		}
		// Orca stores only explicit choices in launch. Older exports used two
		// top-level fields. Permission is always confirmed separately in Tutti.
		model, effort := metadata.Model, metadata.Reasoning
		if metadata.Launch != nil {
			model, effort = metadata.Launch.Model, metadata.Launch.Options["effort"]
			if def.Speed == "" {
				switch metadata.Launch.Options["fastMode"] {
				case "true":
					def.Speed = "fast"
				case "false":
					def.Speed = "standard"
				}
			}
		}
		if def.Model == "" {
			def.Model = model
		}
		if def.ReasoningEffort == "" {
			def.ReasoningEffort = effort
		}
	}
	if def.Instructions == "" {
		def.Instructions = files["SOUL.md"]
	}
	// A separate explicit Tutti selection can authorize Full Access. Existing
	// import callers and metadata retain the read-only ceiling by default.
	if def.Permission != providerregistry.BotFullAccess {
		def.Permission = providerregistry.BotReadOnly
	}
	return nil
}
