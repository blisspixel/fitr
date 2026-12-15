package discovery

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/strictjson"
)

const (
	PublishedScoreCrossingInputSchema = "fitr.published-score-crossing-input.v1"
	PublishedScoreCrossingSchema      = "fitr.published-score-crossing.v1"

	CellObserved     = "observed"
	CellMissing      = "missing"
	CellIncompatible = "incompatible"

	CrossingComplete        = "complete_crossing"
	CrossingSingleModelPair = "single_model_pair_only"
	CrossingIncomparable    = "incomparable"

	QuantUndisclosed = "undisclosed"

	maxPublishedScoreInputBytes = 128 << 10
)

// PublishedScoreEntry keeps submitted model/checkpoint, quant (or explicitly
// "undisclosed"), harness/version, benchmark/split, date, run protocol/budget,
// and source together. It is external provenance, never local measurement.
type PublishedScoreEntry struct {
	Model          string   `json:"model"`
	Quant          string   `json:"quant"`
	Harness        string   `json:"harness"`
	HarnessVersion string   `json:"harness_version"`
	Benchmark      string   `json:"benchmark"`
	Split          string   `json:"split"`
	Date           string   `json:"date"`
	Protocol       string   `json:"protocol"`
	Budget         string   `json:"budget"`
	Source         string   `json:"source"`
	Score          *float64 `json:"score"`
	Unit           string   `json:"unit"`
}

// PublishedScoreTarget declares the 2x2 model-by-harness crossing being read
// back under one benchmark, split, run protocol, budget, and unit.
type PublishedScoreTarget struct {
	Models    [2]string `json:"models"`
	Harnesses [2]string `json:"harnesses"`
	Benchmark string    `json:"benchmark"`
	Split     string    `json:"split"`
	Protocol  string    `json:"protocol"`
	Budget    string    `json:"budget"`
	Unit      string    `json:"unit"`
}

// PublishedScoreCrossingInput is the bounded operator document decoded by
// DecodePublishedScoreCrossingInput.
type PublishedScoreCrossingInput struct {
	Schema  string                `json:"schema"`
	Target  PublishedScoreTarget  `json:"target"`
	Entries []PublishedScoreEntry `json:"entries"`
}

// PublishedScoreCell is one cell of the 2x2 model-by-harness readback.
// Absent or incompatible observations never fill a hole with another protocol.
type PublishedScoreCell struct {
	Model   string               `json:"model"`
	Harness string               `json:"harness"`
	State   string               `json:"state"`
	Reason  string               `json:"reason,omitempty"`
	Entry   *PublishedScoreEntry `json:"entry,omitempty"`
}

// PublishedScoreMatrix is the derived 2x2 provenance readback.
// LocalQualification and GlobalScore are always false.
type PublishedScoreMatrix struct {
	Schema             string                   `json:"schema"`
	Target             PublishedScoreTarget     `json:"target"`
	Cells              [2][2]PublishedScoreCell `json:"cells"`
	CrossingState      string                   `json:"crossing_state"`
	ComparableModel    string                   `json:"comparable_model,omitempty"`
	RefusalReason      string                   `json:"refusal_reason,omitempty"`
	LocalQualification bool                     `json:"local_qualification"`
	GlobalScore        bool                     `json:"global_score"`
}

// DecodePublishedScoreCrossingInput strictly decodes and derives a 2x2
// published-score crossing readback without contacting any remote host.
func DecodePublishedScoreCrossingInput(data []byte) (PublishedScoreMatrix, error) {
	if len(data) == 0 || len(data) > maxPublishedScoreInputBytes {
		return PublishedScoreMatrix{}, errors.New("published score input is empty or exceeds byte bound")
	}
	if err := strictjson.Validate(data); err != nil {
		return PublishedScoreMatrix{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var in PublishedScoreCrossingInput
	if err := dec.Decode(&in); err != nil {
		return PublishedScoreMatrix{}, err
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return PublishedScoreMatrix{}, errors.New("published score input has trailing JSON")
		}
		return PublishedScoreMatrix{}, err
	}
	if in.Schema != PublishedScoreCrossingInputSchema {
		return PublishedScoreMatrix{}, errors.New("unsupported published score input schema")
	}
	return BuildPublishedScoreCrossing(in.Target, in.Entries)
}

// BuildPublishedScoreCrossing constructs a 2x2 model-by-harness readback from
// published evaluation rows. Cells that mix protocols, budgets, benchmarks,
// splits, units, or harness versions stay marked incompatible with an explicit
// reason rather than being pooled or silently filling a hole.
func BuildPublishedScoreCrossing(target PublishedScoreTarget, entries []PublishedScoreEntry) (PublishedScoreMatrix, error) {
	if err := validatePublishedTarget(target); err != nil {
		return PublishedScoreMatrix{}, err
	}
	matrix := PublishedScoreMatrix{
		Schema:             PublishedScoreCrossingSchema,
		Target:             target,
		LocalQualification: false,
		GlobalScore:        false,
	}

	type cellKey struct{ row, col int }
	grouped := make(map[cellKey][]PublishedScoreEntry, 4)
	for _, entry := range entries {
		if err := validatePublishedEntry(entry); err != nil {
			return PublishedScoreMatrix{}, err
		}
		row := indexOf2(target.Models, entry.Model)
		col := indexOf2(target.Harnesses, entry.Harness)
		if row < 0 || col < 0 {
			continue
		}
		grouped[cellKey{row, col}] = append(grouped[cellKey{row, col}], entry)
	}

	for r := range 2 {
		for c := range 2 {
			matrix.Cells[r][c] = classifyPublishedCell(target, target.Models[r], target.Harnesses[c], grouped[cellKey{r, c}])
		}
	}
	checkHarnessColumnVersions(&matrix, target)
	deriveCrossingState(&matrix, target)
	return matrix, nil
}

func checkHarnessColumnVersions(matrix *PublishedScoreMatrix, target PublishedScoreTarget) {
	for c := range 2 {
		top, bottom := &matrix.Cells[0][c], &matrix.Cells[1][c]
		if top.State == CellObserved && bottom.State == CellObserved &&
			top.Entry.HarnessVersion != bottom.Entry.HarnessVersion {
			reason := fmt.Sprintf("harness %s mixes versions %s and %s across models",
				target.Harnesses[c], top.Entry.HarnessVersion, bottom.Entry.HarnessVersion)
			top.State, top.Reason = CellIncompatible, reason
			bottom.State, bottom.Reason = CellIncompatible, reason
		}
	}
}

func deriveCrossingState(matrix *PublishedScoreMatrix, target PublishedScoreTarget) {
	row0OK := matrix.Cells[0][0].State == CellObserved && matrix.Cells[0][1].State == CellObserved
	row1OK := matrix.Cells[1][0].State == CellObserved && matrix.Cells[1][1].State == CellObserved
	switch {
	case row0OK && row1OK:
		matrix.CrossingState = CrossingComplete
	case row0OK && !row1OK:
		matrix.CrossingState = CrossingSingleModelPair
		matrix.ComparableModel = target.Models[0]
		matrix.RefusalReason = fmt.Sprintf(
			"2x2 cross-model comparison refused: %s has missing or incompatible cells; only the matched harness pair for %s is comparable",
			target.Models[1], target.Models[0])
	case !row0OK && row1OK:
		matrix.CrossingState = CrossingSingleModelPair
		matrix.ComparableModel = target.Models[1]
		matrix.RefusalReason = fmt.Sprintf(
			"2x2 cross-model comparison refused: %s has missing or incompatible cells; only the matched harness pair for %s is comparable",
			target.Models[0], target.Models[1])
	default:
		matrix.CrossingState = CrossingIncomparable
		matrix.RefusalReason = "2x2 comparison refused: neither model has a complete matched-protocol harness pair"
	}
}

// Lines renders a concise plain-text 2x2 provenance readback.
func (m PublishedScoreMatrix) Lines() []string {
	lines := []string{
		fmt.Sprintf("%s  %s/%s  protocol=%s  budget=%s", m.Schema, m.Target.Benchmark, m.Target.Split, m.Target.Protocol, m.Target.Budget),
		fmt.Sprintf("state  %s  (published evidence only; not a local qualification or global score)", m.CrossingState),
	}
	if m.ComparableModel != "" {
		lines = append(lines, "comparable_model  "+m.ComparableModel)
	}
	if m.RefusalReason != "" {
		lines = append(lines, "refusal  "+m.RefusalReason)
	}
	for r := range 2 {
		for c := range 2 {
			cell := m.Cells[r][c]
			if cell.State == CellObserved && cell.Entry != nil && cell.Entry.Score != nil {
				lines = append(lines, fmt.Sprintf("cell  %s | %s (%s)  %s  %.4f %s  quant=%s  date=%s  source=%s",
					cell.Model, cell.Harness, cell.Entry.HarnessVersion, cell.State,
					*cell.Entry.Score, cell.Entry.Unit, cell.Entry.Quant, cell.Entry.Date, cell.Entry.Source))
			} else {
				lines = append(lines, fmt.Sprintf("cell  %s | %s  %s  reason=%s",
					cell.Model, cell.Harness, cell.State, cell.Reason))
			}
		}
	}
	return lines
}

func classifyPublishedCell(target PublishedScoreTarget, model, harness string, items []PublishedScoreEntry) PublishedScoreCell {
	cell := PublishedScoreCell{Model: model, Harness: harness}
	if len(items) == 0 {
		cell.State = CellMissing
		cell.Reason = "no published observation for this model and harness"
		return cell
	}
	if len(items) > 1 {
		cell.State = CellIncompatible
		cell.Reason = fmt.Sprintf("multiple published entries (%d) for one model/harness cell cannot be silently pooled", len(items))
		return cell
	}
	entry := clonePublishedEntry(items[0])
	cell.Entry = &entry
	if reason := publishedIncompatibility(target, entry); reason != "" {
		cell.State = CellIncompatible
		cell.Reason = reason
		return cell
	}
	cell.State = CellObserved
	return cell
}

func publishedIncompatibility(target PublishedScoreTarget, entry PublishedScoreEntry) string {
	var reasons []string
	if entry.Benchmark != target.Benchmark {
		reasons = append(reasons, fmt.Sprintf("benchmark %q differs from %q", entry.Benchmark, target.Benchmark))
	}
	if entry.Split != target.Split {
		reasons = append(reasons, fmt.Sprintf("split %q differs from %q", entry.Split, target.Split))
	}
	if entry.Protocol != target.Protocol {
		reasons = append(reasons, fmt.Sprintf("protocol %q differs from %q", entry.Protocol, target.Protocol))
	}
	if entry.Budget != target.Budget {
		reasons = append(reasons, fmt.Sprintf("budget %q differs from %q", entry.Budget, target.Budget))
	}
	if entry.Unit != target.Unit {
		reasons = append(reasons, fmt.Sprintf("unit %q differs from %q", entry.Unit, target.Unit))
	}
	if entry.Score == nil {
		reasons = append(reasons, "published score is absent")
	}
	return strings.Join(reasons, "; ")
}

func validatePublishedTarget(target PublishedScoreTarget) error {
	if !validText(target.Models[0], 256) || !validText(target.Models[1], 256) || target.Models[0] == target.Models[1] {
		return errors.New("published score crossing requires two distinct non-empty models")
	}
	if !validText(target.Harnesses[0], 128) || !validText(target.Harnesses[1], 128) || target.Harnesses[0] == target.Harnesses[1] {
		return errors.New("published score crossing requires two distinct non-empty harnesses")
	}
	if !validText(target.Benchmark, 128) || !validText(target.Split, 128) ||
		!validText(target.Protocol, 256) || !validText(target.Budget, 256) || !validText(target.Unit, 64) {
		return errors.New("published score crossing target requires benchmark, split, protocol, budget, and unit")
	}
	return nil
}

func validatePublishedEntry(entry PublishedScoreEntry) error {
	if !validText(entry.Model, 256) || !validText(entry.Quant, 128) ||
		!validText(entry.Harness, 128) || !validText(entry.HarnessVersion, 128) ||
		!validText(entry.Benchmark, 128) || !validText(entry.Split, 128) ||
		!validText(entry.Protocol, 256) || !validText(entry.Budget, 256) ||
		!validText(entry.Unit, 64) || !validText(entry.Source, 2048) {
		return errors.New("published score entry has missing, oversized, or control-character fields (use \"undisclosed\" when quant or version is undisclosed)")
	}
	parsedDate, err := time.Parse(time.DateOnly, entry.Date)
	if err != nil || parsedDate.Format(time.DateOnly) != entry.Date {
		return errors.New("published score entry date must be YYYY-MM-DD")
	}
	if entry.Score != nil && (math.IsNaN(*entry.Score) || math.IsInf(*entry.Score, 0)) {
		return errors.New("published score must be a finite number")
	}
	if strings.Contains(entry.Source, "://") {
		parsed, err := url.Parse(entry.Source)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") ||
			parsed.Hostname() == "" || parsed.User != nil {
			return errors.New("published score source URL must be HTTP(S) without embedded credentials")
		}
	}
	return nil
}

func clonePublishedEntry(entry PublishedScoreEntry) PublishedScoreEntry {
	copied := entry
	if entry.Score != nil {
		v := *entry.Score
		copied.Score = &v
	}
	return copied
}

func indexOf2(pair [2]string, want string) int {
	if pair[0] == want {
		return 0
	}
	if pair[1] == want {
		return 1
	}
	return -1
}
