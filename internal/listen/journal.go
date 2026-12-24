package listen

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"regexp"
	"strconv"
	"strings"
)

// ServiceLog is what one live service process wrote to the system journal at
// startup. A packaged Ollama runs as its own user, so an ordinary account
// cannot read its environment or open files. The journal is the same daemon
// log, bound here to the process and to the user that owns the socket.
type ServiceLog struct {
	PID     int
	Config  string
	Compute []string
}

const (
	maxJournalBytes = 1 << 20
	maxJournalLine  = 64 << 10
)

var journalListening = regexp.MustCompile(`msg="Listening on (\S+) \(version `)

type journalEntry struct {
	Message string `json:"MESSAGE"`
	PID     string `json:"_PID"`
	UID     string `json:"_UID"`
	Comm    string `json:"_COMM"`
}

// parseServiceLog selects the newest process that announced ep. The fields
// that start with an underscore are set by journald, not by the sender. An
// older process never fills a gap in the newest one.
func parseServiceLog(data []byte, ep Endpoint, uid int, live func(pid, uid int) bool) (ServiceLog, error) {
	var entries []journalEntry
	owner, pid := strconv.Itoa(uid), ""
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(nil, maxJournalLine)
	for scanner.Scan() {
		var entry journalEntry
		if json.Unmarshal(scanner.Bytes(), &entry) != nil || entry.UID != owner || entry.Comm != "ollama" {
			continue
		}
		entries = append(entries, entry)
		if m := journalListening.FindStringSubmatch(entry.Message); len(m) == 2 && announces(m[1], ep) {
			pid = entry.PID
		}
	}
	if scanner.Err() != nil {
		return ServiceLog{}, ErrUnobserved
	}
	number, err := strconv.Atoi(pid)
	if err != nil || number <= 0 || !live(number, uid) {
		return ServiceLog{}, ErrUnobserved
	}
	found := ServiceLog{PID: number}
	for _, entry := range entries {
		if entry.PID != pid {
			continue
		}
		switch {
		case strings.Contains(entry.Message, `msg="server config" env="map[`):
			found.Config = entry.Message
		case strings.Contains(entry.Message, `msg="inference compute"`):
			found.Compute = append(found.Compute, entry.Message)
		}
	}
	if found.Config == "" {
		return ServiceLog{}, ErrUnobserved
	}
	return found, nil
}

func announces(address string, ep Endpoint) bool {
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	port, err := strconv.Atoi(portText)
	ip := net.ParseIP(host)
	if err != nil || port != ep.Port || ip == nil {
		return false
	}
	family := "ipv6"
	if ip.To4() != nil {
		family = "ipv4"
	}
	return Covers(Row{Family: family, IP: ip, Port: port, Wildcard: ip.IsUnspecified()}, ep.Host)
}

// ConfigValue reads one key from the startup map Ollama prints. A key that is
// printed with no value is present and empty.
func (s ServiceLog) ConfigValue(key string) (string, bool) {
	m := regexp.MustCompile(`[\[ ]` + regexp.QuoteMeta(key) + `:([^\s\]]*)`).FindStringSubmatch(s.Config)
	if len(m) != 2 {
		return "", false
	}
	return m[1], true
}
