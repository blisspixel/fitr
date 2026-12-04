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
	// Retry the same adjacent rename for at most half a second of wait, then
	// return the OS error. Never remove the old file to make a retry succeed.
	const retries, interval = 20, 25 * time.Millisecond
	for attempt := 0; ; attempt++ {
		err := os.Rename(source, destination)
		if attempt == retries || (!errors.Is(err, windows.ERROR_ACCESS_DENIED) &&
			!errors.Is(err, windows.ERROR_SHARING_VIOLATION)) {
			return err
		}
		time.Sleep(interval)
	}
}
