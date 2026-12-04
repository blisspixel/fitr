package advise

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ParseFitLog reads the last aggregate device projection in llama.cpp's
// trace. The number does not identify the final settings: a fitter can
// adjust settings without printing a new aggregate. Status is order-sensitive
// because a later successful adjustment can follow an intermediate refusal.
func ParseFitLog(log string) (usedB int64, cannot bool, ok bool) {
	re := regexp.MustCompile(`projected to use (\d+) MiB of device memory`)
	all := re.FindAllStringSubmatch(log, -1)
	if len(all) == 0 {
		return 0, false, false
	}
	n, err := strconv.ParseInt(all[len(all)-1][1], 10, 64)
	const mib = 1 << 20
	if err != nil || n <= 0 || n > math.MaxInt64/mib {
		return 0, false, false
	}
	lastCannot := strings.LastIndex(log, "cannot fulfill")
	lastSuccess := strings.LastIndex(log, "successfully fit params")
	cannot = lastCannot >= 0 && lastCannot > lastSuccess
	return n * mib, cannot, true
}

const maxFitLogBytes = 8 << 20

type fitLogBuffer struct{ buffer bytes.Buffer }

func (b *fitLogBuffer) Write(p []byte) (int, error) {
	if len(p) > maxFitLogBytes-b.buffer.Len() {
		return 0, errors.New("llama-fit-params diagnostics exceed 8 MiB")
	}
	return b.buffer.Write(p)
}

// RunFitParams invokes llama-fit-params when it is on PATH. Missing binary
// is not an error: the caller keeps the weights+KV estimate and says so.
func RunFitParams(ctx context.Context, gguf string, ctxSize int) (usedB int64, cannot bool, err error) {
	bin, err := exec.LookPath("llama-fit-params")
	if err != nil {
		return 0, false, err
	}
	if ctxSize <= 0 {
		ctxSize = 8192
	}
	cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	// llama.cpp b12774 and v1.1.1 emit the aggregate projection at the
	// trace threshold (4). The default prints only the fitted arguments.
	cmd := exec.CommandContext(cctx, bin, "-m", gguf, "-c", strconv.Itoa(ctxSize), "--log-verbosity", "4")
	var buf fitLogBuffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	runErr := cmd.Run()
	if runErr != nil {
		return 0, false, fmt.Errorf("llama-fit-params failed: %w", runErr)
	}
	usedB, cannot, ok := ParseFitLog(buf.buffer.String())
	if !ok {
		return 0, false, errors.New("llama-fit-params produced no projection")
	}
	return usedB, cannot, nil
}
