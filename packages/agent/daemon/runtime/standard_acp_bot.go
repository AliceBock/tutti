package agentruntime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tutti-os/tutti/packages/agent/daemon/providerregistry"
	"github.com/tutti-os/tutti/packages/agent/store-sqlite/canonical"
)

func prepareStandardACPBotProcess(spec *ProcessSpec, session Session) error {
	policy := providerregistry.BotPolicy(spec.Provider)
	if !isIsolatedACPBot(session) {
		return nil
	}
	if policy.MemoryIsolation != providerregistry.BotMemoryIsolatedACP ||
		session.RuntimeContext[canonical.FixedToolAuthorityRuntimeContextKey] != providerregistry.BotFullAccess ||
		session.PermissionModeID != policy.Mode(providerregistry.BotFullAccess) || session.SettingsValue().PlanMode {
		return errors.New("the requested Bot runtime does not match the selected Full Access policy")
	}
	if len(spec.Command) == 0 {
		return errors.New("the selected Bot ACP runtime has no launch command")
	}

	home := sessionEnvValue(session.Env, "TUTTI_BOT_ACP_HOME")
	if !filepath.IsAbs(home) || filepath.Base(home) != "bot-acp" {
		return errors.New("the Bot has no isolated ACP state directory")
	}
	state := filepath.Join(home, "."+strings.TrimPrefix(spec.Provider, "acp:"))
	for _, path := range []string{home, state} {
		info, err := os.Lstat(path)
		if err != nil {
			return fmt.Errorf("open isolated Bot runtime directory: %w", err)
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("the Bot ACP state is not a private directory")
		}
	}
	// HOME and USERPROFILE cover native POSIX and Windows home resolution.
	// Override the provider-specific root as well so explicit config doesn't
	// bypass the private home. With Full Access absolute project paths work.
	spec.Env = append(spec.Env,
		"HOME="+home,
		"USERPROFILE="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, "config"),
		"XDG_DATA_HOME="+filepath.Join(home, "data"),
		"XDG_STATE_HOME="+filepath.Join(home, "state"),
		"XDG_CACHE_HOME="+filepath.Join(home, "cache"),
	)
	switch spec.Provider {
	case "acp:antigravity":
		// The language server treats app-data-dir as a name below its
		// Gemini root. An absolute app-data-dir is rejected by the CLI.
		return appendACPBotArgs(spec, "--gemini-dir", state, "--app-data-dir", "antigravity-cli",
			"--log-file", filepath.Join(state, "tutti-acp.log"), "--process-per-session",
			"--include-default-customizations=false", "--dangerously-skip-permissions")
	case "acp:qoder":
		return appendACPBotArgs(spec, "--config-dir", state, "--setting-sources", "user", "--strict-mcp-config")
	case "acp:dsh":
		for _, argument := range spec.Command[1:] {
			if acpBotFlag(argument) == "--profile" {
				return errors.New("install standalone dsh-acp to run a Bot with a private DeepSeek Harness profile")
			}
		}
		sessions := filepath.Join(state, "sessions")
		spec.Env = append(spec.Env, "DSH_HOME="+state, "DSH_SESSION_ROOT="+sessions, "DSH_AGENTS_HOME="+filepath.Join(state, "agents"))
		return appendACPBotArgs(spec, "--session-root", sessions, "--permission-mode", "danger-full-access")
	case "acp:hermes":
		spec.Env = append(spec.Env, "HERMES_HOME="+state, "HERMES_PROFILE=",
			"HERMES_CONFIG="+filepath.Join(state, "config.yaml"), "HERMES_ENV="+filepath.Join(state, ".env"))
	}
	return nil
}

func isIsolatedACPBot(session Session) bool {
	return session.RuntimeContext[canonical.BotMemoryIsolationRuntimeContextKey] == providerregistry.BotMemoryIsolatedACP
}

func (a *standardACPAdapter) botStartupMode(session Session, mode string) (string, error) {
	if !isIsolatedACPBot(session) {
		return mode, nil
	}
	if session.Provider == "acp:antigravity" {
		// Antigravity does not advertise the extension's host-side
		// full-access ID. Its native process flag owns authorization.
		return "", nil
	}
	wanted := providerregistry.BotPolicy(session.Provider).FullAccessMode
	if session.Provider == "acp:dsh" {
		wanted = "danger-full-access"
	}
	if !a.sessionConfigOptionAdvertisesValue(session.AgentSessionID, "mode", wanted) {
		return "", fmt.Errorf("the isolated %s ACP session did not advertise its Bot permission mode %q", session.Provider, wanted)
	}
	return wanted, nil
}

func appendACPBotArgs(spec *ProcessSpec, args ...string) error {
	for i := 0; i < len(args); {
		argument := args[i]
		flag := acpBotFlag(argument)
		_, value, inline := strings.Cut(argument, "=")
		option := args[i : i+1]
		i++
		if !inline && i < len(args) && !strings.HasPrefix(args[i], "--") {
			value = args[i]
			option = args[i-1 : i+1]
			i++
		}
		alreadySet := false
		for index := 1; index < len(spec.Command); index++ {
			existing := spec.Command[index]
			if acpBotFlag(existing) != flag {
				continue
			}
			_, existingValue, hasValue := strings.Cut(existing, "=")
			if !hasValue && value != "" && index+1 < len(spec.Command) {
				existingValue = spec.Command[index+1]
			}
			if existingValue != value || alreadySet {
				return fmt.Errorf("the ACP runtime launch conflicts with the Bot-controlled argument %s", flag)
			}
			alreadySet = true
		}
		if !alreadySet {
			spec.Command = append(spec.Command, option...)
		}
	}
	return nil
}

func acpBotFlag(arg string) string {
	flag, _, _ := strings.Cut(arg, "=")
	return strings.ReplaceAll(flag, "_", "-")
}
