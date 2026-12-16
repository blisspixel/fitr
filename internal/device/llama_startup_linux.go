package device

import (
	"net"

	"github.com/blisspixel/fitr/internal/listen"
)

// Require both reads to describe one instance. In particular, never merge
// arguments from a replacement listener with the first server's environment.
func observeLlamaStartup(endpoint string) (map[string]string, string) {
	empty := map[string]string{}
	ep, err := listen.ParseEndpoint(endpoint)
	if err != nil || !net.ParseIP(ep.Host).IsLoopback() {
		return empty, ConfigSourceUnobserved
	}
	pid, start, err := listen.LlamaListener(ep)
	if err != nil {
		return empty, ConfigSourceUnobserved
	}
	argv, err := listen.ListenerCmdline(ep)
	if err != nil || len(argv) == 0 {
		return empty, ConfigSourceUnobserved
	}
	env, err := listen.ListenerEnviron(ep)
	if err != nil {
		return empty, ConfigSourceUnobserved
	}
	current, ticks, err := listen.LlamaListener(ep)
	if err != nil || current != pid || ticks != start {
		return empty, ConfigSourceUnobserved
	}
	return llamaStartupConfig(ParseLlamaServerArgv(argv, env))
}
