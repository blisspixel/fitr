package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func blockedReceipt(t *testing.T) (string, windows.Handle) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "receipt.json")
	if err := os.WriteFile(path, []byte("prior"), 0o600); err != nil {
		t.Fatal(err)
	}
	filename, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(filename, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	return path, handle
}

func TestWriteRecoversWhenWindowsReaderCloses(t *testing.T) {
	path, handle := blockedReceipt(t)
	closed := make(chan error, 1)
	time.AfterFunc(100*time.Millisecond, func() { closed <- windows.CloseHandle(handle) })
	err := Write(path, []byte("replacement"), 0o600)
	if closeErr := <-closed; closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	checkReceiptAfterReplacement(t, path, "replacement")
}

func TestWriteKeepsReceiptWhenWindowsReaderStaysOpen(t *testing.T) {
	path, handle := blockedReceipt(t)
	defer func() {
		if err := windows.CloseHandle(handle); err != nil {
			t.Error(err)
		}
	}()
	err := Write(path, []byte("replacement"), 0o600)
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		t.Fatalf("expected Windows replacement refusal, got %v", err)
	}
	checkReceiptAfterReplacement(t, path, "prior")
}

func checkReceiptAfterReplacement(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("receipt = %q, %v, want %q", data, err, want)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Fatalf("unexpected files after replacement: %v, %v", entries, err)
	}
}

func TestWriteSurvivesLongerTransientWindowsReader(t *testing.T) {
	path, handle := blockedReceipt(t)
	closed := make(chan error, 1)
	time.AfterFunc(time.Second, func() { closed <- windows.CloseHandle(handle) })
	err := Write(path, []byte("replacement"), 0600)
	if closeErr := <-closed; closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatalf("reader released the receipt after one second: %v", err)
	}
	checkReceiptAfterReplacement(t, path, "replacement")
}
