package listen

import (
	"net"
	"testing"
)

func TestClassifyOwnershipLoopbackAndSupervisors(t *testing.T) {
	t.Run("loopback systemd service", func(t *testing.T) {
		rep := ClassifyOwnership(OwnershipInput{
			Endpoint:       "http://127.0.0.1:11434",
			ListenerStatus: StatusObserved,
			Row:            &Row{Family: "ipv4", IP: net.ParseIP("127.0.0.1"), Port: 11434, PID: 4242},
			Cgroup:         "0::/system.slice/ollama.service",
			ParentPID:      1,
			ParentName:     "systemd",
		})
		if rep.Mutates || !rep.LocalEndpoint || rep.BindScope != "loopback_only" || rep.LoopbackOnly == nil || !*rep.LoopbackOnly {
			t.Fatalf("unexpected socket classification: %+v", rep)
		}
		if rep.ProcessKind != "supervised_service" || rep.Supervisor != "systemd" || rep.PID != 4242 {
			t.Fatalf("unexpected supervisor classification: %+v", rep)
		}
	})

	t.Run("wildcard user session process", func(t *testing.T) {
		rep := ClassifyOwnership(OwnershipInput{
			Endpoint:       "http://127.0.0.1:8080",
			ListenerStatus: StatusObserved,
			Row:            &Row{Family: "ipv4", IP: net.IPv4zero, Port: 8080, PID: 9001, Wildcard: true},
			ParentPID:      500,
			ParentName:     "bash",
		})
		if rep.BindScope != "wildcard" || rep.LoopbackOnly == nil || *rep.LoopbackOnly {
			t.Fatalf("wildcard must not be loopback-only: %+v", rep)
		}
		if rep.ProcessKind != "user_session" || rep.Supervisor != "none" {
			t.Fatalf("expected user_session/none, got %+v", rep)
		}
	})

	t.Run("homebrew and ollama desktop supervisors", func(t *testing.T) {
		hb := ClassifyOwnership(OwnershipInput{
			Endpoint: "http://localhost:11434", ListenerStatus: StatusObserved,
			Row: &Row{Family: "ipv4", IP: net.ParseIP("127.0.0.1"), Port: 11434, PID: 100}, LaunchdLabel: "homebrew.mxcl.ollama",
		})
		if hb.ProcessKind != "supervised_service" || hb.Supervisor != "homebrew" {
			t.Fatalf("homebrew classification = %+v", hb)
		}
		desk := ClassifyOwnership(OwnershipInput{
			Endpoint: "http://127.0.0.1:11434", ListenerStatus: StatusObserved,
			Row: &Row{Family: "ipv4", IP: net.ParseIP("127.0.0.1"), Port: 11434, PID: 200}, ParentPID: 150, ParentName: "ollama app.exe",
		})
		if desk.ProcessKind != "supervised_service" || desk.Supervisor != "ollama_desktop" {
			t.Fatalf("desktop classification = %+v", desk)
		}
	})
}

func TestClassifyOwnershipUnobservedStaysUnobserved(t *testing.T) {
	rep := ClassifyOwnership(OwnershipInput{Endpoint: "http://127.0.0.1:11434"})
	if rep.Mutates || rep.ListenerStatus != StatusUnobserved || rep.BindScope != "unobserved" ||
		rep.LoopbackOnly != nil || rep.ProcessKind != "unobserved" || rep.Supervisor != "unobserved" {
		t.Fatalf("unobserved report fabricated fields: %+v", rep)
	}
}
