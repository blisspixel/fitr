//go:build linux

package listen

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const journalTimeout = 3 * time.Second

// OllamaServiceLog reads the startup records of the Ollama service listening
// on ep. An account without journal access gets ErrUnobserved.
func OllamaServiceLog(ep Endpoint) (ServiceLog, error) {
	uid, err := listenerUID(procRoot, ep)
	if err != nil {
		return ServiceLog{}, err
	}
	data, err := readServiceJournal(uid)
	if err != nil {
		return ServiceLog{}, err
	}
	return parseServiceLog(data, ep, uid, func(pid, owner int) bool { return liveOllama(procRoot, pid, owner) })
}

// listenerUID is the owner of the listening socket. The kernel publishes it
// even when the process belongs to another user. Two owners are ambiguous.
func listenerUID(root string, ep Endpoint) (int, error) {
	if !ep.Local || ep.Port < 1 {
		return 0, ErrUnobserved
	}
	rows, err := readListenRows(root)
	if err != nil {
		return 0, err
	}
	uid := -1
	for _, row := range rows {
		if row.Row.Port != ep.Port || !Covers(row.Row, ep.Host) {
			continue
		}
		if row.UID < 0 || (uid >= 0 && uid != row.UID) {
			return 0, ErrUnobserved
		}
		uid = row.UID
	}
	if uid < 0 {
		return 0, ErrNoListener
	}
	return uid, nil
}

func liveOllama(root string, pid, uid int) bool {
	dir := filepath.Join(root, strconv.Itoa(pid))
	comm, err := os.ReadFile(filepath.Join(dir, "comm"))
	if err != nil || strings.TrimSpace(string(comm)) != "ollama" {
		return false
	}
	info, err := os.Stat(dir)
	if err != nil {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == uid
}

func readServiceJournal(uid int) ([]byte, error) {
	path, err := exec.LookPath("journalctl")
	if err != nil {
		return nil, ErrUnobserved
	}
	ctx, cancel := context.WithTimeout(context.Background(), journalTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--boot", "--quiet", "--no-pager", "--output=json",
		"--output-fields=MESSAGE,_PID,_UID,_COMM", "--lines=64",
		`--grep=msg="(server config|inference compute|Listening on )`, "--case-sensitive=yes",
		"_COMM=ollama", "_UID="+strconv.Itoa(uid))
	cmd.WaitDelay = 250 * time.Millisecond
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, ErrUnobserved
	}
	if err := cmd.Start(); err != nil {
		return nil, ErrUnobserved
	}
	data, readErr := io.ReadAll(io.LimitReader(stdout, maxJournalBytes+1))
	if len(data) > maxJournalBytes {
		cancel()
	}
	if err := cmd.Wait(); err != nil || readErr != nil || len(data) > maxJournalBytes {
		return nil, ErrUnobserved
	}
	return data, nil
}
