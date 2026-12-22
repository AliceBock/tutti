package runtimeprep

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// BotACPHomeEnv is consumed by the Standard ACP adapter at the process boundary.
const BotACPHomeEnv = "TUTTI_BOT_ACP_HOME"

type botACPPreparer struct{}

func (botACPPreparer) Provider() string { return "" }

func (botACPPreparer) Prepare(_ context.Context, input ProviderPrepareInput) (ProviderPrepareResult, error) {
	home := filepath.Join(input.RuntimeRoot, "bot-acp")
	directory := strings.TrimPrefix(input.Provider, "acp:")
	state, err := prepareBotACPDirectory(home, "."+directory)
	if err != nil {
		return ProviderPrepareResult{}, err
	}
	var credentials []string
	userHome, _ := os.UserHomeDir()
	source := ""
	if userHome != "" {
		source = filepath.Join(userHome, "."+directory)
	}
	switch input.Provider {
	case "acp:antigravity":
		// This file is used by OAuth-based native clients on installations
		// that store their login in Gemini's credential directory.
		if userHome != "" {
			source = filepath.Join(userHome, ".gemini")
		}
		credentials = []string{"oauth_creds.json"}
	case "acp:qoder":
		credentials = []string{".auth/user", ".auth/machine_id", ".keychain-salt"}
	case "acp:dsh":
		if configured := strings.TrimSpace(os.Getenv("DSH_HOME")); configured != "" {
			if !filepath.IsAbs(configured) {
				return ProviderPrepareResult{}, errors.New("the Bot needs an absolute DSH_HOME for native model credentials")
			}
			source = configured
		}
		credentials = []string{".credentials.yaml"}
	case "acp:hermes":
		source = resolveExtensionRuntimeSourceHome(ExtensionRuntimeHome{SourceEnvVar: "HERMES_HOME", SourceDefaultRel: ".hermes"})
		credentials = []string{"auth.json"}
		if err := prepareBotHermesConfig(source, state); err != nil {
			return ProviderPrepareResult{}, err
		}
		if err := prepareBotHermesCredentials(source, state); err != nil {
			return ProviderPrepareResult{}, err
		}
	default:
		return ProviderPrepareResult{}, fmt.Errorf("isolated Bot state is unavailable for %q", input.Provider)
	}
	for _, name := range credentials {
		if err := seedBotACPCredential(source, state, name); err != nil {
			return ProviderPrepareResult{}, err
		}
	}
	// Bot instructions are provided with the prompt. Never materialize user
	// extensions, native skills or a shared provider-home overlay here.
	input.Manifest.RecordManagedFile(home, "provider-bot-acp-home", true)
	result := ProviderPrepareResult{Cwd: input.Cwd, Env: []string{BotACPHomeEnv + "=" + home}}
	if input.Provider == "acp:hermes" {
		result.Env = append(result.Env, "HERMES_HOME="+state)
	}
	return result, nil
}

func prepareBotACPDirectory(root, name string) (string, error) {
	for _, path := range []string{root, filepath.Join(root, name)} {
		if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("prepare isolated Bot directory: %w", err)
		}
		info, err := os.Lstat(path)
		if err != nil {
			return "", err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("isolated Bot state must be a private directory")
		}
	}
	return filepath.Join(root, name), nil
}

func seedBotACPCredential(source, state, name string) error {
	if source == "" {
		return nil
	}
	name = filepath.FromSlash(name)
	destination := filepath.Join(state, name)
	if info, err := os.Lstat(destination); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("isolated Bot credential must be a regular file")
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	value, err := os.ReadFile(filepath.Join(source, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read Bot runtime credential %q: %w", name, err)
	}
	if _, err := prepareBotACPDirectory(state, filepath.Dir(name)); err != nil {
		return err
	}
	return writeAuthFileAtomically(destination, value)
}

func prepareBotHermesConfig(source, state string) error {
	config := map[string]any{}
	if source != "" {
		raw, err := os.ReadFile(filepath.Join(source, "config.yaml"))
		switch {
		case err == nil:
			var user map[string]any
			if err := yaml.Unmarshal(raw, &user); err != nil {
				return errors.New("Hermes model settings for the Bot are invalid")
			}
			// Only model routing crosses into the Bot. The ACP profile keeps
			// its own user memory, plugins, MCP, instructions and skill roots.
			for _, key := range []string{"model", "providers", "custom_providers"} {
				if value, ok := user[key]; ok {
					config[key] = value
				}
			}
		case !errors.Is(err, os.ErrNotExist):
			return err
		}
	}
	config["memory"] = map[string]any{"memory_enabled": false, "user_profile_enabled": false}
	content, err := yaml.Marshal(config)
	if err != nil {
		return err
	}
	return writeAuthFileAtomically(filepath.Join(state, "config.yaml"), content)
}

func prepareBotHermesCredentials(source, state string) error {
	if source == "" {
		return nil
	}
	file, err := os.Open(filepath.Join(source, ".env"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open Hermes model credentials for the Bot: %w", err)
	}
	defer file.Close()
	var credentials strings.Builder
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		key, _, _ := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		switch strings.TrimSpace(key) {
		case "OPENAI_API_KEY", "OPENAI_BASE_URL", "ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL",
			"OPENROUTER_API_KEY", "OPENROUTER_BASE_URL", "DEEPSEEK_API_KEY", "DEEPSEEK_BASE_URL",
			"GOOGLE_API_KEY", "GEMINI_API_KEY", "GROQ_API_KEY", "KIMI_API_KEY", "MINIMAX_API_KEY",
			"NOUS_API_KEY", "ZAI_API_KEY", "GLM_API_KEY", "DASHSCOPE_API_KEY", "QWEN_API_KEY",
			"AI_GATEWAY_API_KEY", "OPENCODE_API_KEY", "HERMES_INFERENCE_API_KEY", "HERMES_INFERENCE_BASE_URL":
			credentials.WriteString(line)
			credentials.WriteByte('\n')
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read Hermes model credentials for the Bot: %w", err)
	}
	return writeAuthFileAtomically(filepath.Join(state, ".env"), []byte(credentials.String()))
}
