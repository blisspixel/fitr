//go:build !linux

package device

func observeLlamaStartup(string) (map[string]string, string) {
	return map[string]string{}, ConfigSourceUnobserved
}
