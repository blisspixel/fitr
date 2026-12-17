package atomicfile

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

func replace(source, destination string) error {
	// A Windows reader may briefly block rename by omitting delete sharing.
	// MoveFileEx can return access denied for this as well as for permissions.
	// Short readers usually release quickly. Allow up to two seconds of
	// backoff for a slower reader, then return the original OS failure.
	// Never remove the old file to make a retry succeed.
	remaining, interval := 2*time.Second, 25*time.Millisecond
	for {
		err := os.Rename(source, destination)
		if remaining == 0 || (!errors.Is(err, windows.ERROR_ACCESS_DENIED) &&
			!errors.Is(err, windows.ERROR_SHARING_VIOLATION)) {
			return err
		}
		delay := min(interval, remaining)
		time.Sleep(delay)
		remaining -= delay
		interval = min(2*interval, 200*time.Millisecond)
	}
}
