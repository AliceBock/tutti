package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
)

// PersonalAgent's read-only knowledge/search interface uses the installation's
// interpreter and explicit config. It is called only in independent Bot chats.
func searchPersonalAgent(ctx context.Context, config string, scope bot.Scope, query string) ([]bot.ExperienceRecord, error) {
	root := filepath.Dir(filepath.Dir(config))
	python := filepath.Join(root, ".venv", "bin", "python")
	if runtime.GOOS == "windows" {
		python = filepath.Join(root, ".venv", "Scripts", "python.exe")
	}
	for _, file := range []string{python, filepath.Join(root, "run.py"), config} {
		if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
			return nil, bot.ErrUnavailable
		}
	}
	ctx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	command := exec.CommandContext(ctx, python, "-B", "-E", "-s", "-X", "utf8", filepath.Join(root, "run.py"),
		"knowledge", "search", "--config", config, "--query="+clip(query, 500), "--limit", "8", "--summary", "--json")
	command.Dir = root
	var output boundedPersonalAgentOutput
	command.Stdout = &output
	if err := command.Run(); err != nil {
		return nil, bot.ErrUnavailable
	}
	var response struct {
		Status   string `json:"status"`
		ReadOnly bool   `json:"read_only"`
		Results  []struct {
			SourceID string `json:"source_id"`
			Title    string `json:"title"`
			Claim    string `json:"claim"`
			Count    int    `json:"independent_validation_count"`
		} `json:"results"`
	}
	if json.Unmarshal(output.buffer.Bytes(), &response) != nil || response.Results == nil || response.Status != "ok" || !response.ReadOnly {
		return nil, bot.ErrUnavailable
	}
	records := make([]bot.ExperienceRecord, 0, len(response.Results))
	seen := make(map[string]bool)
	for _, result := range response.Results {
		if result.SourceID == "" || seen[result.SourceID] {
			continue
		}
		seen[result.SourceID] = true
		experience := externalRecord(scope, "PersonalAgent", result.SourceID, strings.TrimSpace(result.Title+"\n"+result.Claim))
		if result.Count > 0 {
			experience.Support = []string{"PersonalAgent independent cases: " + strconv.Itoa(result.Count)}
		}
		records = append(records, experience)
	}
	return records, nil
}

type boundedPersonalAgentOutput struct{ buffer bytes.Buffer }

func (output *boundedPersonalAgentOutput) Write(value []byte) (int, error) {
	if output.buffer.Len()+len(value) > 128*1024 {
		return 0, errors.New("PersonalAgent response exceeds limit")
	}
	return output.buffer.Write(value)
}
