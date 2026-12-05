package experiment

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	VLLMScrapeLimit = 1 << 20
	vllmSeriesLimit = 256
	maxVLLMCount    = 1<<53 - 1
)

var vllmCounterNames = []string{
	"vllm:request_success_total",
	"vllm:time_to_first_token_seconds_count",
	"vllm:e2e_request_latency_seconds_count",
	"vllm:request_queue_time_seconds_count",
}

// vLLM 0.34.0 defines these series and labels in vllm/v1/metrics/loggers.py.
// The pinned exporter emits them in Prometheus 0.0.4 text.
// Parse the sample's labels, including Prometheus quote, newline and backslash
// escapes. Other exposition features never become a counter observation.
var vllmLabelPattern = regexp.MustCompile(`^([a-zA-Z_][a-zA-Z0-9_]*)[ \t]*=[ \t]*("(?:[^"\\\r\n]|\\["\\n])*")[ \t]*([,}])`)

type VLLMCounterObservation struct {
	Metric       string  `json:"metric"`
	SeriesSHA256 string  `json:"series_sha256,omitempty"`
	FinishReason string  `json:"finish_reason,omitempty"`
	Before       *uint64 `json:"before,omitempty"`
	After        *uint64 `json:"after,omitempty"`
	NetIncrease  *uint64 `json:"net_increase,omitempty"`
	State        string  `json:"state"`
}

type VLLMCounterReport struct {
	Schema       string                   `json:"schema"`
	Profile      string                   `json:"profile"`
	Deployment   string                   `json:"declared_deployment_sha256"`
	Continuity   string                   `json:"continuity"`
	Observations []VLLMCounterObservation `json:"observations"`
}

type vllmCounter struct {
	metric, reason string
	value          uint64
}

// CompareVLLMCounters reports an arithmetic difference for identical series.
// A nondecreasing sample pair cannot establish exporter continuity.
func CompareVLLMCounters(before, after io.Reader, model, deployment string) (VLLMCounterReport, error) {
	left, err := readVLLMCounters(before, model)
	if err != nil {
		return VLLMCounterReport{}, fmt.Errorf("before scrape: %w", err)
	}
	right, err := readVLLMCounters(after, model)
	if err != nil {
		return VLLMCounterReport{}, fmt.Errorf("after scrape: %w", err)
	}
	report := VLLMCounterReport{
		Schema: "fitr.experiment.vllm-counters.v1", Profile: "vllm-0.34.0-prometheus-text",
		Deployment: deployment, Continuity: "unverified",
	}
	present := make(map[string]bool)
	for key, sample := range left {
		other, ok := right[key]
		report.Observations = append(report.Observations, compareVLLMCounter(key, sample, other, true, ok))
		present[sample.metric] = true
	}
	for key, sample := range right {
		if _, ok := left[key]; !ok {
			report.Observations = append(report.Observations, compareVLLMCounter(key, vllmCounter{}, sample, false, true))
			present[sample.metric] = true
		}
	}
	for _, metric := range vllmCounterNames {
		if !present[metric] {
			report.Observations = append(report.Observations, VLLMCounterObservation{Metric: metric, State: "missing_both"})
		}
	}
	slices.SortFunc(report.Observations, func(a, b VLLMCounterObservation) int {
		if order := cmp.Compare(a.Metric, b.Metric); order != 0 {
			return order
		}
		return cmp.Compare(a.SeriesSHA256, b.SeriesSHA256)
	})
	return report, nil
}

func compareVLLMCounter(key string, left, right vllmCounter, before, after bool) VLLMCounterObservation {
	row := VLLMCounterObservation{SeriesSHA256: key}
	if before {
		row.Metric, row.FinishReason, row.Before = left.metric, left.reason, &left.value
	}
	if after {
		row.Metric, row.FinishReason, row.After = right.metric, right.reason, &right.value
	}
	switch {
	case !before:
		row.State = "missing_before"
	case !after:
		row.State = "missing_after"
	case right.value < left.value:
		row.State = "decreased"
	default:
		increase := right.value - left.value
		row.NetIncrease, row.State = &increase, "net_change"
	}
	return row
}

func readVLLMCounters(r io.Reader, model string) (map[string]vllmCounter, error) {
	limited := &io.LimitedReader{R: r, N: VLLMScrapeLimit + 1}
	scanner := bufio.NewScanner(limited)
	counters := make(map[string]vllmCounter)
	for scanner.Scan() {
		key, sample, err := parseVLLMLine(scanner.Text(), model)
		if err != nil {
			return nil, err
		}
		if key == "" {
			continue
		}
		if _, exists := counters[key]; exists || len(counters) >= vllmSeriesLimit {
			return nil, errors.New("duplicate or excess vLLM counter series")
		}
		counters[key] = sample
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read bounded vLLM scrape: %w", err)
	}
	if limited.N == 0 {
		return nil, fmt.Errorf("vLLM scrape exceeds %d bytes", VLLMScrapeLimit)
	}
	return counters, nil
}

func parseVLLMLine(line, model string) (string, vllmCounter, error) {
	line = strings.TrimSpace(line)
	end := strings.IndexAny(line, "{ \t")
	if end < 0 {
		end = len(line)
	}
	metric := line[:end]
	if !slices.Contains(vllmCounterNames, metric) {
		return "", vllmCounter{}, nil
	}
	if !utf8.ValidString(line) {
		return "", vllmCounter{}, errors.New("invalid UTF-8 in selected vLLM metric")
	}
	labels, value, err := splitVLLMSample(line[end:])
	if err != nil {
		return "", vllmCounter{}, fmt.Errorf("%s: %w", metric, err)
	}
	if labels["model_name"] == "" || labels["engine"] == "" ||
		(metric == vllmCounterNames[0] && labels["finished_reason"] == "") {
		return "", vllmCounter{}, fmt.Errorf("%s is missing required vLLM labels", metric)
	}
	if labels["model_name"] != model {
		return "", vllmCounter{}, nil
	}
	count, err := parseVLLMCount(value)
	if err != nil {
		return "", vllmCounter{}, fmt.Errorf("%s: %w", metric, err)
	}
	key, err := factorDigest("vllm-series", struct {
		Metric string
		Labels map[string]string
	}{metric, labels})
	reason := labels["finished_reason"]
	// FINISH_REASON_STRINGS in vLLM 0.34.0's vllm/v1/engine/__init__.py.
	switch reason {
	case "", "stop", "length", "abort", "error", "repetition":
	default:
		reason = "other"
	}
	return key, vllmCounter{metric: metric, reason: reason, value: count}, err
}

func splitVLLMSample(raw string) (map[string]string, string, error) {
	raw, ok := strings.CutPrefix(raw, "{")
	if !ok {
		return nil, "", errors.New("expected a labeled counter")
	}
	labels := make(map[string]string)
	for {
		raw = strings.TrimLeft(raw, " \t")
		pairs := vllmLabelPattern.FindStringSubmatch(raw)
		if pairs == nil {
			return nil, "", errors.New("malformed counter labels")
		}
		if _, exists := labels[pairs[1]]; exists || len(labels) >= 16 {
			return nil, "", errors.New("duplicate or excess counter labels")
		}
		value, err := strconv.Unquote(pairs[2])
		if err != nil {
			return nil, "", errors.New("invalid counter label encoding")
		}
		labels[pairs[1]] = value
		raw = raw[len(pairs[0]):]
		if pairs[3] == "}" {
			fields := strings.Fields(raw)
			if len(fields) != 1 {
				return nil, "", errors.New("expected one sample value")
			}
			return labels, fields[0], nil
		}
	}
}

func parseVLLMCount(value string) (uint64, error) {
	whole, fraction, decimal := strings.Cut(value, ".")
	n, err := strconv.ParseUint(whole, 10, 64)
	if err != nil || n > maxVLLMCount || (decimal && (fraction == "" || strings.Trim(fraction, "0") != "")) {
		return 0, errors.New("expected an exact nonnegative integer counter")
	}
	return n, nil
}
