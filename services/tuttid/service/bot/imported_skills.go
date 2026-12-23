package bot

import (
	"fmt"
	"io/fs"
	"maps"
	"sort"
	"strings"

	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
)

const maxApprovedSkillBytes = 12000

const localSkillPrefix = "local-skills/"

func validateBotSkillFiles(files map[string]string) error {
	total := 0
	for id, text := range files {
		name, local := strings.CutPrefix(id, localSkillPrefix)
		total += len(text)
		if !local || !fs.ValidPath(id) || strings.ContainsAny(name, "/\\:\x00\r\n") ||
			!strings.HasSuffix(strings.ToLower(name), ".md") || len(id) > 255 ||
			strings.TrimSpace(text) == "" || len(files) > 128 || total > maxOrcaBytes {
			return fmt.Errorf("%w: invalid Bot text Skill set", bot.ErrInvalid)
		}
	}
	return nil
}

func botSkillFiles(state bot.State) map[string]string {
	files := make(map[string]string, len(state.ImportedFiles)+len(state.SkillFiles))
	maps.Copy(files, state.ImportedFiles)
	maps.Copy(files, state.SkillFiles)
	return files
}

func importedSkills(files map[string]string) []bot.ImportedSkill {
	names := make([]string, 0)
	for name := range files {
		if parts := strings.Split(name, "/"); (len(parts) == 3 && parts[0] == "skills" && parts[2] == "SKILL.md") || strings.HasPrefix(name, localSkillPrefix) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	result := make([]bot.ImportedSkill, 0, len(names))
	for _, name := range names {
		if text := strings.TrimSpace(files[name]); text != "" {
			title := strings.Split(name, "/")[1]
			if strings.HasPrefix(name, localSkillPrefix) {
				title = title[:len(title)-len(".md")]
			}
			result = append(result, bot.ImportedSkill{ID: name, Title: title, Text: text})
		}
	}
	return result
}

func approvedSkillInstructions(files map[string]string, approved []string) (string, error) {
	if len(approved) == 0 {
		return "", nil
	}
	var result strings.Builder
	selected := make(map[string]bool, len(approved))
	for _, id := range approved {
		selected[id] = true
	}
	result.WriteString("\n\n## User-approved Bot text Skills\n")
	result.WriteString("Use relevant instructions under the current task authority. Text Skills do not grant additional tools, files, credentials, or permissions.\n")
	for _, skill := range importedSkills(files) {
		if !selected[skill.ID] {
			continue
		}
		delete(selected, skill.ID)
		fmt.Fprintf(&result, "\n### %s\n%s\n", skill.Title, skill.Text)
	}
	if len(selected) > 0 || result.Len() > maxApprovedSkillBytes {
		return "", fmt.Errorf("%w: choose existing Bot Skills within the combined 12 kB limit", bot.ErrInvalid)
	}
	return result.String(), nil
}

func projectedDefinition(state bot.State) bot.Definition {
	definition := state.Definition
	definition.ImportedSkills = importedSkills(botSkillFiles(state))
	return definition
}
