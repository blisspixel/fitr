package device

import (
	"sort"
	"strings"

	"github.com/blisspixel/fitr/internal/listen"
)

const argvEnvConflictPrefix = "conflict:argv="

// ConfigConflict records an explicit disagreement between a local listener's
// argv option and its environment variable (#148).
type ConfigConflict struct {
	Key       string `json:"key"`
	ArgvValue string `json:"argv_value"`
	EnvValue  string `json:"env_value"`
	Source    string `json:"source"`
}

// ListenerConfigObservation holds merged listener configuration values
// alongside explicit argv-vs-environment conflicts without silent overwrite.
type ListenerConfigObservation struct {
	Values    map[string]string `json:"values,omitempty"`
	Conflicts []ConfigConflict  `json:"conflicts,omitempty"`
}

// FormatArgvEnvConflict encodes an argv-vs-environment disagreement into a
// deterministic value marker that survives Fingerprint.Config without adding
// fields to the frozen 15-field Fingerprint schema.
func FormatArgvEnvConflict(argvVal, envVal string) string {
	return argvEnvConflictPrefix + argvVal + ";env=" + envVal
}

// ParseArgvEnvConflict decodes a value encoded by FormatArgvEnvConflict.
func ParseArgvEnvConflict(raw string) (argvVal, envVal string, ok bool) {
	if !strings.HasPrefix(raw, argvEnvConflictPrefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(raw, argvEnvConflictPrefix)
	a, e, cut := strings.Cut(rest, ";env=")
	if !cut {
		return "", "", false
	}
	return a, e, true
}

// Conflicts returns all argv-vs-environment conflicts parsed in c, sorted by key.
func (c LlamaServerLaunchConfig) Conflicts() []ConfigConflict {
	var out []ConfigConflict
	for k, opt := range c.Options {
		if opt.Source != "argv_env_conflict" {
			continue
		}
		out = append(out, ConfigConflict{
			Key:       k,
			ArgvValue: opt.Value,
			EnvValue:  opt.EnvValue,
			Source:    opt.Source,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// MergeListenerArgvAndEnv merges observed listener environment and argv
// readings without silently overwriting conflicting environment settings.
func MergeListenerArgvAndEnv(argv []string, env map[string]string) ListenerConfigObservation {
	merged := make(map[string]string, len(env))
	for k, v := range env {
		merged[k] = v
	}
	if len(argv) <= 1 {
		return ListenerConfigObservation{Values: merged}
	}
	launch := ParseLlamaServerArgv(argv, env)
	conflicts := launch.Conflicts()
	for k, opt := range launch.Options {
		if opt.Source == "argv_env_conflict" {
			merged[k] = FormatArgvEnvConflict(opt.Value, opt.EnvValue)
			continue
		}
		merged[k] = opt.Value
	}
	return ListenerConfigObservation{
		Values:    merged,
		Conflicts: conflicts,
	}
}

// readListenerConfig is the initial environment of the process bound to the
// measured endpoint. Tests replace it. Any error, including a listener that
// cannot be named, is unobserved configuration.
var (
	readListenerConfig = readListenerEnviron
	readProcEnviron    = listen.ListenerEnviron
	readProcCmdline    = listen.ListenerCmdline
)

func readListenerEnviron(endpoint string) (map[string]string, error) {
	ep, err := listen.ParseEndpoint(endpoint)
	if err != nil || !ep.Local {
		return nil, listen.ErrUnobserved
	}
	env, envErr := readProcEnviron(ep)
	argv, argvErr := readProcCmdline(ep)
	if envErr != nil && argvErr != nil {
		return nil, envErr
	}
	if argvErr != nil {
		argv = nil
	}
	return MergeListenerArgvAndEnv(argv, env).Values, nil
}

var readOllamaServiceLog = listen.OllamaServiceLog

// observeOllamaServiceLog covers the packaged Linux service, whose environment
// belongs to another user (#256). The journal is that daemon's own log, and
// listen binds it to the live process and the socket owner. It reports the
// values Ollama resolved, including defaults the environment never names.
func observeOllamaServiceLog(endpoint string, cfg map[string]string) (map[string]string, string) {
	ep, err := listen.ParseEndpoint(endpoint)
	if err != nil || !ep.Local {
		return cfg, ConfigSourceUnobserved
	}
	service, err := readOllamaServiceLog(ep)
	if err != nil {
		return cfg, ConfigSourceUnobserved
	}
	for _, key := range configKeys {
		if value, ok := service.ConfigValue(key); ok {
			cfg[key] = value
		}
	}
	return cfg, ConfigSourceServerLog
}
