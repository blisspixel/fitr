package listen

import (
	"errors"
	"strings"
)

const OwnershipReportSchema = "fitr.listen.ownership.v1"

// OwnershipInput holds read-only socket and process metadata observed for one
// serving endpoint. Missing or unreadable fields stay empty/zero so the report
// stays unobserved rather than guessing.
type OwnershipInput struct {
	Endpoint           string
	Row                *Row
	ListenerStatus     string
	ProcessName        string
	ParentPID          int
	ParentName         string
	Cgroup             string
	LaunchdLabel       string
	WindowsServiceName string
}

// OwnershipReport is the read-only serving-process ownership classification
// required before any tune command may consider mutation (ROADMAP.md).
type OwnershipReport struct {
	Schema         string   `json:"schema"`
	Endpoint       string   `json:"endpoint"`
	LocalEndpoint  bool     `json:"local_endpoint"`
	ListenerStatus string   `json:"listener_status"`
	PID            int      `json:"pid,omitempty"`
	BindScope      string   `json:"bind_scope"`
	LoopbackOnly   *bool    `json:"loopback_only,omitempty"`
	ProcessKind    string   `json:"process_kind"`
	Supervisor     string   `json:"supervisor"`
	Mutates        bool     `json:"mutates"`
	Notes          []string `json:"notes,omitempty"`
}

// InspectOwnership inspects the local socket table and read-only process
// metadata for rawEndpoint without signaling, restarting, or modifying any
// process. Remote or unreadable endpoints stay unobserved.
func InspectOwnership(rawEndpoint string) OwnershipReport {
	ep, err := ParseEndpoint(rawEndpoint)
	if err != nil {
		return ClassifyOwnership(OwnershipInput{
			Endpoint:       rawEndpoint,
			ListenerStatus: StatusUnobserved,
		})
	}
	if !ep.Local {
		rep := ClassifyOwnership(OwnershipInput{
			Endpoint:       rawEndpoint,
			ListenerStatus: StatusUnobserved,
		})
		rep.Notes = append(rep.Notes, "endpoint is not local; listener ownership cannot be observed locally")
		return rep
	}
	in := inspectOwnershipOS(ep)
	in.Endpoint = rawEndpoint
	return ClassifyOwnership(in)
}

// selectCoveringRow picks one representative covering row for ep when exactly
// one PID owns all covering sockets. If any covering row for that PID is
// wildcard or non-loopback, that broader exposure is returned so loopback-only
// is never overstated.
func selectCoveringRow(rows []Row, host string, port int) (*Row, string) {
	pid, err := SelectPID(rows, host, port)
	if err != nil {
		if errors.Is(err, ErrNoListener) {
			return nil, StatusNone
		}
		return nil, StatusUnobserved
	}
	var chosen *Row
	for i := range rows {
		r := rows[i]
		if r.Port != port || r.PID != pid || !Covers(r, host) {
			continue
		}
		if chosen == nil || (!chosen.Wildcard && r.Wildcard) ||
			(chosen.IP != nil && chosen.IP.IsLoopback() && r.IP != nil && !r.IP.IsLoopback()) {
			cp := r
			chosen = &cp
		}
	}
	if chosen == nil {
		return nil, StatusUnobserved
	}
	return chosen, StatusObserved
}

// ClassifyOwnership produces a read-only ownership report from observed socket
// and process metadata. It never signals, restarts, or modifies any process.
func ClassifyOwnership(in OwnershipInput) OwnershipReport {
	report := OwnershipReport{
		Schema:         OwnershipReportSchema,
		Endpoint:       strings.TrimSpace(in.Endpoint),
		ListenerStatus: in.ListenerStatus,
		BindScope:      "unobserved",
		ProcessKind:    "unobserved",
		Supervisor:     "unobserved",
		Mutates:        false,
	}
	if report.ListenerStatus == "" {
		report.ListenerStatus = StatusUnobserved
	}
	if ep, err := ParseEndpoint(in.Endpoint); err == nil {
		report.LocalEndpoint = ep.Local
	}
	classifySocketScope(&report, in.Row)
	classifyProcessSupervisor(&report, in)
	return report
}

func classifySocketScope(report *OwnershipReport, row *Row) {
	if row == nil || row.IP == nil {
		return
	}
	if row.PID > 0 {
		report.PID = row.PID
	}
	if row.Wildcard {
		loopback := false
		report.BindScope = "wildcard"
		report.LoopbackOnly = &loopback
		report.Notes = append(report.Notes, "socket binds a wildcard address and is not loopback-only")
		return
	}
	if row.IP.IsLoopback() {
		loopback := true
		report.BindScope = "loopback_only"
		report.LoopbackOnly = &loopback
		return
	}
	loopback := false
	report.BindScope = "non_loopback"
	report.LoopbackOnly = &loopback
	report.Notes = append(report.Notes, "socket binds a non-loopback interface")
}

func classifyProcessSupervisor(report *OwnershipReport, in OwnershipInput) {
	cgroup := strings.ToLower(in.Cgroup)
	launchd := strings.ToLower(strings.TrimSpace(in.LaunchdLabel))
	parent := strings.ToLower(strings.TrimSpace(in.ParentName))
	winSvc := strings.TrimSpace(in.WindowsServiceName)

	switch {
	case strings.Contains(cgroup, ".service"):
		report.ProcessKind = "supervised_service"
		report.Supervisor = "systemd"
		report.Notes = append(report.Notes, "supervised by systemd; signaling the PID alone races the supervisor")
	case strings.Contains(launchd, "homebrew"):
		report.ProcessKind = "supervised_service"
		report.Supervisor = "homebrew"
		report.Notes = append(report.Notes, "supervised by Homebrew launchd service; service definition may pin start-time knobs")
	case launchd != "" || parent == "launchd":
		report.ProcessKind = "supervised_service"
		report.Supervisor = "launchd"
		report.Notes = append(report.Notes, "supervised by launchd; signaling the PID alone races the supervisor")
	case winSvc != "" || parent == "services.exe":
		report.ProcessKind = "supervised_service"
		report.Supervisor = "windows_service"
		report.Notes = append(report.Notes, "supervised as a Windows service")
	case strings.Contains(parent, "ollama app") || parent == "ollama.app":
		report.ProcessKind = "supervised_service"
		report.Supervisor = "ollama_desktop"
		report.Notes = append(report.Notes, "supervised by Ollama desktop app; respawns stopped children and sweeps stray servers by image name")
	case in.ParentPID > 1 || (parent != "" && parent != "systemd" && parent != "init"):
		report.ProcessKind = "user_session"
		report.Supervisor = "none"
	}
}
