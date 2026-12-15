//go:build linux

package autoruntime

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLinuxProcessGuardAndOpenLockedReadAndProtectDir(t *testing.T) {
	if err := supported(); err != nil {
		t.Fatalf("linux supported() = %v, want nil", err)
	}
	dir := t.TempDir()
	if err := protectDirectory(dir); err != nil {
		t.Fatalf("protectDirectory: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("dir perm = %o, want 0700", info.Mode().Perm())
	}

	reg := filepath.Join(dir, "bin")
	if err := os.WriteFile(reg, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := openLockedRead(reg)
	if err != nil {
		t.Fatalf("openLockedRead regular file: %v", err)
	}
	_ = f.Close()

	link := filepath.Join(dir, "link")
	if err := os.Symlink(reg, link); err != nil {
		t.Fatal(err)
	}
	if _, err := openLockedRead(link); err == nil {
		t.Fatal("openLockedRead must refuse symlink")
	}

	cmd := exec.Command("/bin/sleep", "30")
	guard, err := startProcess(cmd)
	if err != nil {
		t.Fatalf("startProcess: %v", err)
	}
	if err := guard.alive(); err != nil {
		t.Fatalf("expected child alive: %v", err)
	}
	if err := guard.stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if err := guard.alive(); err == nil {
		t.Fatal("expected exited error after stop")
	}
}

func TestLinuxListenerOwnedLoopbackVsWildcardAndWrongPID(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	if err := listenerOwned(os.Getpid(), port); err != nil {
		t.Fatalf("listenerOwned(self, %d) = %v, want nil", port, err)
	}
	if err := listenerOwned(os.Getpid()+999999, port); err == nil {
		t.Fatal("listenerOwned must reject wrong PID")
	}

	wild, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Skipf("wildcard bind unavailable: %v", err)
	}
	defer wild.Close()
	wPort := wild.Addr().(*net.TCPAddr).Port
	if err := listenerOwned(os.Getpid(), wPort); err == nil {
		t.Fatal("listenerOwned must refuse wildcard listener")
	}
}
