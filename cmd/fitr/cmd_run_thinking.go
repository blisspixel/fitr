package main

import (
	"fmt"
	"strings"

	"github.com/blisspixel/fitr/internal/record"
)

func (run *runExecution) attachThinkingMode() error {
	if !strings.EqualFold(run.backend.Name(), "ollama") {
		return nil
	}
	tm, err := record.NewOllamaThinkingModeReceipt(run.resolved.Info.Thinking)
	if err != nil {
		return fmt.Errorf("record ollama thinking mode: %w", err)
	}
	run.result.ThinkingMode = tm
	return nil
}
