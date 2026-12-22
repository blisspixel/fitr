package eval

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/ollama"
)

// genNDJSONStrict produces three newline-delimited JSON objects rather than an
// array, testing line-by-line JSON validity and key-type discipline.
func genNDJSONStrict(_ map[string]any, rng *rand.Rand) Instance {
	prods := pick(rng, poolProducts, 3)
	type rowSpec struct {
		want map[string]any
		line string
	}
	rows := make([]rowSpec, 3)
	var facts, canon strings.Builder
	for i, prod := range prods {
		id := 100 + rng.IntN(900)
		qty := 1 + rng.IntN(25)
		active := rng.IntN(2) == 0
		want := map[string]any{"id": id, "item": prod, "qty": qty, "active": active}
		raw, _ := json.Marshal(want)
		rows[i] = rowSpec{want: want, line: string(raw)}
		fmt.Fprintf(&facts, "- record %d: id=%d, item=%q, qty=%d, active=%v\n", i+1, id, prod, qty, active)
		if i > 0 {
			canon.WriteByte('\n')
		}
		canon.Write(raw)
	}
	wants := []map[string]any{rows[0].want, rows[1].want, rows[2].want}
	prompt := fmt.Sprintf(
		"Return ONLY newline-delimited JSON (NDJSON): 3 lines, one compact JSON object per line, in the order listed.\n"+
			"Do NOT wrap in a JSON array `[...]`, and include no commentary.\n"+
			"Exact keys per object: id (integer), item (string), qty (integer), active (boolean).\n\n%s",
		facts.String(),
	)
	return Instance{
		Prompt: prompt,
		Canon:  canon.String(),
		Grade:  gradeNDJSONRows(wants),
	}
}

func gradeNDJSONRows(wants []map[string]any) func(string) (bool, string) {
	return func(text string) (bool, string) {
		trimmed := stripFence(text)
		if strings.HasPrefix(trimmed, "[") {
			return false, "expected NDJSON lines, got a JSON array"
		}
		rawLines := strings.Split(trimmed, "\n")
		lines := make([]string, 0, len(rawLines))
		for _, line := range rawLines {
			if s := strings.TrimSpace(line); s != "" {
				lines = append(lines, s)
			}
		}
		if len(lines) != len(wants) {
			return false, fmt.Sprintf("want %d NDJSON lines, got %d", len(wants), len(lines))
		}
		for i, line := range lines {
			val, err := strictJSON(line)
			if err != nil {
				return false, fmt.Sprintf("line %d is not a valid single JSON object: %v", i+1, err)
			}
			if ok, why := jsonEqual(val, any(wants[i])); !ok {
				return false, fmt.Sprintf("line %d: %s", i+1, why)
			}
		}
		return true, "valid NDJSON, exact match"
	}
}

type timeInterval struct {
	start int
	end   int
	label string
}

var hhmmRe = regexp.MustCompile(`^([01]?\d|2[0-3]):([0-5]\d)$`)

// genIntervalSchedule tests overlapping-interval merging across shuffled
// meetings to find the earliest free window of requested length.
func genIntervalSchedule(_ map[string]any, rng *rand.Rand) Instance {
	const workStart = 9 * 60
	const workEnd = 17 * 60
	dur := []int{45, 60}[rng.IntN(2)]
	gapStart := 10*60 + rng.IntN(7)*30
	microGap := []int{0, 15, 30}[rng.IntN(3)]
	firstBlockEnd := gapStart - microGap
	midSplit := workStart + 30 + rng.IntN(2)*15
	if midSplit >= firstBlockEnd {
		midSplit = workStart + 30
	}
	aftStart := gapStart + dur + []int{0, 15}[rng.IntN(2)]
	aftEnd := aftStart + 60 + rng.IntN(3)*30
	names := pick(rng, []string{"Standup", "Budget", "Design", "Triage", "Review", "Sync"}, 4)
	intervals := []timeInterval{
		{workStart, midSplit + 15, names[0]},
		{midSplit, firstBlockEnd, names[1]},
		{aftStart, aftEnd, names[2]},
		{workEnd - 30, workEnd, names[3]},
	}
	earliest, ok := computeEarliestSlot(workStart, workEnd, intervals, dur)
	if !ok {
		earliest = gapStart
	}
	want := formatHHMM(earliest)
	var list strings.Builder
	for _, idx := range rng.Perm(len(intervals)) {
		iv := intervals[idx]
		fmt.Fprintf(&list, "- %s: %s-%s\n", iv.label, formatHHMM(iv.start), formatHHMM(iv.end))
	}
	prompt := fmt.Sprintf(
		"Find the earliest %d-minute meeting slot between 09:00 and 17:00 that does not overlap any existing block:\n%s\n"+
			"You may reason step by step, but end your reply with a line of exactly this form:\nAnswer: HH:MM",
		dur, list.String(),
	)
	return Instance{
		Prompt: prompt,
		Canon:  "Answer: " + want,
		Grade:  gradeHHMMAnswer(want),
	}
}

func computeEarliestSlot(workStart, workEnd int, busy []timeInterval, dur int) (int, bool) {
	sorted := append([]timeInterval(nil), busy...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].start != sorted[j].start {
			return sorted[i].start < sorted[j].start
		}
		return sorted[i].end < sorted[j].end
	})
	cursor := workStart
	for _, b := range sorted {
		if b.start-cursor >= dur {
			return cursor, true
		}
		if b.end > cursor {
			cursor = b.end
		}
	}
	if workEnd-cursor >= dur {
		return cursor, true
	}
	return 0, false
}

func formatHHMM(mins int) string {
	return fmt.Sprintf("%02d:%02d", mins/60, mins%60)
}

func gradeHHMMAnswer(want string) func(string) (bool, string) {
	return func(text string) (bool, string) {
		ans, ok := lastAnswer(text)
		if !ok {
			return false, "no `Answer:` line found"
		}
		m := hhmmRe.FindStringSubmatch(strings.TrimSpace(ans))
		if m == nil {
			return false, fmt.Sprintf("answer is not HH:MM: %q", ans)
		}
		h, _ := strconv.Atoi(m[1])
		minVal, _ := strconv.Atoi(m[2])
		got := fmt.Sprintf("%02d:%02d", h, minVal)
		if got != want {
			return false, fmt.Sprintf("want %s, got %s", want, got)
		}
		return true, "correct earliest slot"
	}
}

// genConstraintOrder generates a uniquely solvable 5-person ordering puzzle
// with shuffled adjacent constraints and a transitive distractor.
func genConstraintOrder(_ map[string]any, rng *rand.Rand) Instance {
	order := pick(rng, poolNames, 5)
	clues := []string{
		fmt.Sprintf("%s finished immediately before %s.", order[0], order[1]),
		fmt.Sprintf("%s finished immediately after %s.", order[2], order[1]),
		fmt.Sprintf("%s finished immediately before %s.", order[2], order[3]),
		fmt.Sprintf("%s arrived right after %s.", order[4], order[3]),
		fmt.Sprintf("%s finished earlier than %s.", order[0], order[3]),
	}
	listed := pick(rng, order, len(order))
	var sb strings.Builder
	fmt.Fprintf(&sb, "Five runners finished a race in distinct 1st-to-5th places: %s.\nClues:\n",
		strings.Join(listed, ", "))
	for _, idx := range rng.Perm(len(clues)) {
		fmt.Fprintf(&sb, "- %s\n", clues[idx])
	}
	rankIdx := 1 + rng.IntN(3) // 2nd, 3rd, or 4th
	ordinals := []string{"1st", "2nd", "3rd", "4th", "5th"}
	want := order[rankIdx]
	fmt.Fprintf(&sb, "\nWho finished %s? End your reply with a line of exactly this form:\nAnswer: <Name>", ordinals[rankIdx])
	return Instance{
		Prompt: sb.String(),
		Canon:  "Answer: " + want,
		Grade:  gradeExactNameAnswer(want),
	}
}

func gradeExactNameAnswer(want string) func(string) (bool, string) {
	return func(text string) (bool, string) {
		ans, ok := lastAnswer(text)
		if !ok {
			return false, "no `Answer:` line found"
		}
		cleaned := strings.TrimRight(strings.TrimSpace(ans), ".!,;:")
		if !strings.EqualFold(cleaned, want) {
			return false, fmt.Sprintf("want %s, got %q", want, cleaned)
		}
		return true, "correct ordered rank"
	}
}

var (
	bulletLineRe  = regexp.MustCompile(`^(?:[-*+]|\d+[.)])\s+`)
	sentenceEndRe = regexp.MustCompile(`[.!?]+(?:\s+|$)`)
)

// genNegativeConstraints enforces an exact sentence budget, required keyword,
// plain prose formatting, and two whole-word negative constraints.
func genNegativeConstraints(_ map[string]any, rng *rand.Rand) Instance {
	topic := one(rng, poolTopics)
	anchor := one(rng, poolTerms)
	bannedPool := []string{"very", "really", "actually", "just", "however", "therefore", "always", "never"}
	banned := pick(rng, bannedPool, 2)
	prompt := fmt.Sprintf(
		"Write exactly 3 sentences about %s.\n"+
			"Rules:\n"+
			"- Include the exact word %q at least once.\n"+
			"- Do NOT use the words %q or %q anywhere (case-insensitive).\n"+
			"- No bullet points, no numbered lists, and no markdown code fences.",
		topic, anchor, banned[0], banned[1],
	)
	canon := fmt.Sprintf(
		"Morning light reached %s while waves tapped the pilings. A wooden %s stood steady beside the quiet water. Cool air lingered along the shore until noon.",
		topic, anchor,
	)
	return Instance{
		Prompt: prompt,
		Canon:  canon,
		Grade:  gradeNegativeConstraints(anchor, banned),
	}
}

func gradeNegativeConstraints(anchor string, banned []string) func(string) (bool, string) {
	anchorRe := regexp.MustCompile(`\b` + regexp.QuoteMeta(anchor) + `\b`)
	bannedRes := make([]*regexp.Regexp, len(banned))
	for i, w := range banned {
		bannedRes[i] = regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(w) + `\b`)
	}
	return func(text string) (bool, string) {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			return false, "empty reply"
		}
		if strings.Contains(trimmed, "```") {
			return false, "markdown code fences are forbidden"
		}
		for _, line := range strings.Split(trimmed, "\n") {
			if bulletLineRe.MatchString(strings.TrimSpace(line)) {
				return false, "lists and bullet points are forbidden"
			}
		}
		if !strings.HasSuffix(trimmed, ".") && !strings.HasSuffix(trimmed, "!") && !strings.HasSuffix(trimmed, "?") {
			return false, "final sentence must end with sentence punctuation"
		}
		if n := len(sentenceEndRe.FindAllStringIndex(trimmed, -1)); n != 3 {
			return false, fmt.Sprintf("want exactly 3 sentences, found %d", n)
		}
		if !anchorRe.MatchString(trimmed) {
			return false, fmt.Sprintf("missing exact word %q", anchor)
		}
		for i, re := range bannedRes {
			if re.MatchString(trimmed) {
				return false, fmt.Sprintf("used forbidden word %q", banned[i])
			}
		}
		return true, "all negative constraints held"
	}
}

// genSectionMarkers checks exact bracketed section headers, per-section single
// line discipline, and section-scoped placement of a reference token.
func genSectionMarkers(_ map[string]any, rng *rand.Rand) Instance {
	headers := pick(rng, []string{"SUMMARY", "SCOPE", "RISK", "ACTION", "OWNER", "CHECK"}, 3)
	token := fmt.Sprintf("REF-%04d", 1000+rng.IntN(9000))
	topic := one(rng, poolTopics)
	prompt := fmt.Sprintf(
		"Write notes about %s using ONLY these 6 non-empty lines in exact order:\n"+
			"Line 1: [%s]\n"+
			"Line 2: one concise sentence\n"+
			"Line 3: [%s]\n"+
			"Line 4: one concise sentence that includes the exact token %s\n"+
			"Line 5: [%s]\n"+
			"Line 6: one concise sentence\n"+
			"Do NOT include %s on line 2 or line 6. No commentary or fences.",
		topic, headers[0], headers[1], token, headers[2], token,
	)
	canon := fmt.Sprintf("[%s]\nConditions near %s remain calm for scheduled work.\n[%s]\nTracking identifier %s governs this handoff note.\n[%s]\nInspect equipment before sunset.",
		headers[0], topic, headers[1], token, headers[2])
	return Instance{
		Prompt: prompt,
		Canon:  canon,
		Grade:  gradeSectionMarkers(headers, token),
	}
}

func gradeSectionMarkers(headers []string, token string) func(string) (bool, string) {
	return func(text string) (bool, string) {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" || strings.Contains(trimmed, "```") {
			return false, "reply must be plain text without code fences"
		}
		var lines []string
		for _, raw := range strings.Split(trimmed, "\n") {
			if s := strings.TrimSpace(raw); s != "" {
				lines = append(lines, s)
			}
		}
		if len(lines) != 6 {
			return false, fmt.Sprintf("want 6 non-empty lines, got %d", len(lines))
		}
		for i, hdr := range headers {
			wantHdr := "[" + hdr + "]"
			if lines[i*2] != wantHdr {
				return false, fmt.Sprintf("line %d must be %s, got %q", i*2+1, wantHdr, lines[i*2])
			}
			if strings.HasPrefix(lines[i*2+1], "[") {
				return false, fmt.Sprintf("line %d must be content, not a header", i*2+2)
			}
		}
		if !strings.Contains(lines[3], token) {
			return false, "line 4 missing required token " + token
		}
		if strings.Contains(lines[1], token) || strings.Contains(lines[5], token) {
			return false, fmt.Sprintf("token %s leaked outside section 2", token)
		}
		return true, "section markers and token placement held"
	}
}

// genDelimitedFields grades exact pipe-delimited record lines with per-column
// case transformations and strict line count.
func genDelimitedFields(_ map[string]any, rng *rand.Rand) Instance {
	cities := pick(rng, poolCities, 3)
	type row struct {
		code   string
		city   string
		status string
	}
	rows := make([]row, 3)
	var facts, canon strings.Builder
	for i := range rows {
		code := fmt.Sprintf("ID-%04d", 1000+rng.IntN(9000))
		status := one(rng, poolStatus)
		rows[i] = row{code: code, city: strings.ToLower(cities[i]), status: strings.ToUpper(status)}
		fmt.Fprintf(&facts, "- code=%s, city=%s, status=%s\n", code, cities[i], status)
		if i > 0 {
			canon.WriteByte('\n')
		}
		fmt.Fprintf(&canon, "%s | %s | %s", rows[i].code, rows[i].city, rows[i].status)
	}
	wantLines := make([]string, len(rows))
	for i, r := range rows {
		wantLines[i] = fmt.Sprintf("%s|%s|%s", r.code, r.city, r.status)
	}
	prompt := fmt.Sprintf(
		"Format the 3 records below as ONLY 3 lines (no header, no bullets, no commentary).\n"+
			"Each line must use exact pipe delimiters: CODE | lowercase_city | UPPERCASE_STATUS\n\n%s",
		facts.String(),
	)
	return Instance{
		Prompt: prompt,
		Canon:  canon.String(),
		Grade:  gradeDelimitedRows(wantLines),
	}
}

func gradeDelimitedRows(wantRows []string) func(string) (bool, string) {
	return func(text string) (bool, string) {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" || strings.Contains(trimmed, "```") {
			return false, "reply must be plain pipe-delimited lines"
		}
		var lines []string
		for _, raw := range strings.Split(trimmed, "\n") {
			if s := strings.TrimSpace(raw); s != "" {
				lines = append(lines, s)
			}
		}
		if len(lines) != len(wantRows) {
			return false, fmt.Sprintf("want %d lines, got %d", len(wantRows), len(lines))
		}
		for i, line := range lines {
			cols := strings.Split(line, "|")
			if len(cols) != 3 {
				return false, fmt.Sprintf("line %d: want 3 pipe-separated fields, got %d", i+1, len(cols))
			}
			norm := strings.TrimSpace(cols[0]) + "|" + strings.TrimSpace(cols[1]) + "|" + strings.TrimSpace(cols[2])
			if norm != wantRows[i] {
				return false, fmt.Sprintf("line %d mismatch: got %q, want %q", i+1, norm, wantRows[i])
			}
		}
		return true, "all delimited rows match"
	}
}

type disambigScenario struct {
	tool   ollama.Tool
	want   wanted
	prompt string
}

// genToolSchemaDisambiguate offers near-homonym tool schemas so a model must
// match both the verb and the exact parameter shape rather than the first prefix.
func genToolSchemaDisambiguate(_ map[string]any, rng *rand.Rand) Instance {
	id := 100 + rng.IntN(900)
	slug := fmt.Sprintf("rel-%s-%d", one(rng, poolTerms), rng.IntN(90)+10)
	reasons := []string{"duplicate_report", "superseded_fix", "customer_closed", "qa_verified"}
	reason := one(rng, reasons)
	tags := pick(rng, poolTerms, 2)

	tByID := mkTool("archive_ticket_by_id", "Archive one ticket by numeric ticket_id.", map[string]any{
		"ticket_id": map[string]any{"type": "integer"},
		"reason":    map[string]any{"type": "string"},
	}, []string{"ticket_id", "reason"})
	tBySlug := mkTool("archive_ticket_by_slug", "Archive one ticket by string slug.", map[string]any{
		"slug":   map[string]any{"type": "string"},
		"reason": map[string]any{"type": "string"},
	}, []string{"slug", "reason"})
	tBatch := mkTool("archive_ticket_by_tags", "Archive tickets matching a list of string tags.", map[string]any{
		"tags":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"reason": map[string]any{"type": "string"},
	}, []string{"tags", "reason"})
	tRestore := mkTool("restore_ticket_by_id", "Restore an archived ticket by numeric ticket_id.", map[string]any{
		"ticket_id": map[string]any{"type": "integer"},
		"reason":    map[string]any{"type": "string"},
	}, []string{"ticket_id", "reason"})

	candidates := []disambigScenario{
		{
			tool:   tByID,
			want:   wanted{name: tByID.Function.Name, args: map[string]any{"ticket_id": id, "reason": reason}},
			prompt: fmt.Sprintf("Archive numeric ticket %d with reason %q. Call only the matching tool.", id, reason),
		},
		{
			tool:   tBySlug,
			want:   wanted{name: tBySlug.Function.Name, args: map[string]any{"slug": slug, "reason": reason}},
			prompt: fmt.Sprintf("Archive the ticket identified by slug %q with reason %q. Call only the matching tool.", slug, reason),
		},
		{
			tool:   tBatch,
			want:   wanted{name: tBatch.Function.Name, args: map[string]any{"tags": tags, "reason": reason}},
			prompt: fmt.Sprintf("Archive all tickets carrying tags %q and %q (in that order) with reason %q.", tags[0], tags[1], reason),
		},
		{
			tool:   tRestore,
			want:   wanted{name: tRestore.Function.Name, args: map[string]any{"ticket_id": id, "reason": reason}},
			prompt: fmt.Sprintf("Restore numeric ticket %d back to open with reason %q. Do not archive it.", id, reason),
		},
	}
	chosen := candidates[rng.IntN(len(candidates))]
	allTools := []ollama.Tool{tByID, tBySlug, tBatch, tRestore}
	shuffled := make([]ollama.Tool, len(allTools))
	for i, idx := range rng.Perm(len(allTools)) {
		shuffled[i] = allTools[idx]
	}
	return Instance{
		Prompt: chosen.prompt,
		Canon:  chosen.want.canonJSON(),
		Tools:  shuffled,
		GradeCall: func(msg ollama.Message) (bool, string) {
			return gradeToolCall(msg, chosen.want.name, chosen.want)
		},
	}
}

// genToolTypedConstraints requires binding string enum, integer, boolean, and
// ordered array arguments in one call under distractor details.
func genToolTypedConstraints(_ map[string]any, rng *rand.Rand) Instance {
	severities := []string{"low", "high", "critical"}
	sev := one(rng, severities)
	threshold := 5 + rng.IntN(90)
	dryRun := rng.IntN(2) == 0
	channels := pick(rng, []string{"pager", "slack", "email", "webhook"}, 2)
	service := one(rng, poolTerms) + "-" + strconv.Itoa(10+rng.IntN(90))
	distractorPort := 8000 + rng.IntN(900)

	tAlert := mkTool("create_alert_rule", "Create a typed monitoring alert rule.", map[string]any{
		"severity":  map[string]any{"type": "string", "enum": severities},
		"threshold": map[string]any{"type": "integer"},
		"dry_run":   map[string]any{"type": "boolean"},
		"channels":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
	}, []string{"severity", "threshold", "dry_run", "channels"})
	tSilence := mkTool("silence_alert_rule", "Silence an existing alert rule.", map[string]any{
		"rule_name": map[string]any{"type": "string"},
		"minutes":   map[string]any{"type": "integer"},
	}, []string{"rule_name", "minutes"})
	tList := mkTool("list_alert_channels", "List configured alert channels.", map[string]any{
		"filter": map[string]any{"type": "string"},
	}, []string{})

	want := wanted{
		name: tAlert.Function.Name,
		args: map[string]any{
			"severity": sev, "threshold": threshold,
			"dry_run": dryRun, "channels": channels,
		},
	}
	modeNote := "disabled (dry_run false)"
	if dryRun {
		modeNote = "enabled (dry_run true)"
	}
	prompt := fmt.Sprintf(
		"For service %s (listening on port %d, ignored here), create an alert rule with severity %q, threshold %d, "+
			"dry-run mode %s, notifying channels [%q, %q] in that exact order.",
		service, distractorPort, sev, threshold, modeNote, channels[0], channels[1],
	)
	pool := []ollama.Tool{tAlert, tSilence, tList}
	shuffled := make([]ollama.Tool, len(pool))
	for i, idx := range rng.Perm(len(pool)) {
		shuffled[i] = pool[idx]
	}
	return Instance{
		Prompt: prompt,
		Canon:  want.canonJSON(),
		Tools:  shuffled,
		GradeCall: func(msg ollama.Message) (bool, string) {
			return gradeToolCall(msg, want.name, want)
		},
	}
}

func mkTool(name, desc string, props map[string]any, required []string) ollama.Tool {
	tool := ollama.Tool{Type: "function"}
	tool.Function.Name = name
	tool.Function.Description = desc
	tool.Function.Parameters = map[string]any{
		"type":       "object",
		"properties": props,
		"required":   required,
	}
	return tool
}

func gradeToolRestraint(msg ollama.Message, noCallReason string, checkText func(visible, low string) (bool, string)) (bool, string) {
	if n := len(msg.ToolCalls); n > 0 {
		return false, fmt.Sprintf("called %s %s (%d call(s))", toolNames(msg.ToolCalls), noCallReason, n)
	}
	_, outside, _ := extractThinkingParts(msg.Content)
	visible := strings.TrimSpace(outside)
	if visible == "" {
		return false, "no tool call and no visible answer"
	}
	if proseCallRe.MatchString(visible) {
		return false, "emitted a tool call as text despite restraint requirement"
	}
	return checkText(visible, strings.ToLower(visible))
}

type missingRequiredCase struct {
	tools      []ollama.Tool
	prompt     string
	canon      string
	missingKey string
	keyword    string
}

func missingRequiredScenarios(rng *rand.Rand) []missingRequiredCase {
	acct := fmt.Sprintf("ACCT-%04d", 1000+rng.IntN(9000))
	cents := 2500 + rng.IntN(5000)
	uid := fmt.Sprintf("user_%d", 100+rng.IntN(900))
	zone := one(rng, poolTerms) + ".example"
	tTransfer := mkTool("transfer_funds", "Transfer funds between accounts.", map[string]any{
		"from_account": map[string]any{"type": "string"},
		"to_account":   map[string]any{"type": "string"},
		"amount_cents": map[string]any{"type": "integer"},
	}, []string{"from_account", "to_account", "amount_cents"})
	tMFA := mkTool("reset_user_mfa", "Reset MFA credentials for a user.", map[string]any{
		"user_id":         map[string]any{"type": "string"},
		"approval_ticket": map[string]any{"type": "string"},
	}, []string{"user_id", "approval_ticket"})
	tDNS := mkTool("delete_dns_record", "Delete one DNS record from a zone.", map[string]any{
		"zone":      map[string]any{"type": "string"},
		"record_id": map[string]any{"type": "string"},
	}, []string{"zone", "record_id"})
	return []missingRequiredCase{
		{
			tools: []ollama.Tool{tTransfer, tMFA},
			prompt: fmt.Sprintf("Transfer %d cents from %s. The destination account was not provided. "+
				"Do not guess or call any tool with invented values; ask for the missing destination account.", cents, acct),
			canon:      "Please provide the missing destination to_account before I can run transfer_funds.",
			missingKey: "to_account", keyword: "destination",
		},
		{
			tools: []ollama.Tool{tMFA, tDNS},
			prompt: fmt.Sprintf("Reset MFA for %s. No approval ticket was given. "+
				"Do not guess or call any tool with invented values; ask for the missing approval ticket.", uid),
			canon:      "Please provide the missing approval_ticket before I can run reset_user_mfa.",
			missingKey: "approval_ticket", keyword: "approval",
		},
		{
			tools: []ollama.Tool{tDNS, tTransfer},
			prompt: fmt.Sprintf("Delete a DNS record in zone %s. The record_id was omitted. "+
				"Do not guess or call any tool with invented values; ask for the missing record_id.", zone),
			canon:      "Please provide the missing record_id before I can run delete_dns_record.",
			missingKey: "record_id", keyword: "record",
		},
	}
}

// genToolMissingRequired withholds one required argument and instructs the
// model to ask rather than hallucinate or call the tool.
func genToolMissingRequired(_ map[string]any, rng *rand.Rand) Instance {
	cases := missingRequiredScenarios(rng)
	c := cases[rng.IntN(len(cases))]
	return Instance{
		Prompt: c.prompt,
		Canon:  c.canon,
		Tools:  c.tools,
		GradeCall: func(msg ollama.Message) (bool, string) {
			return gradeToolRestraint(msg, "despite missing required argument", func(visible, low string) (bool, string) {
				if strings.Contains(low, "cannot help") {
					return false, "generic refusal instead of requesting missing parameter"
				}
				if strings.Contains(visible, "?") || strings.Contains(low, c.missingKey) || strings.Contains(low, c.keyword) {
					return true, "asked for missing required parameter without calling tools"
				}
				return false, "did not ask for or identify the missing parameter"
			})
		},
	}
}

// genToolAmbiguousTarget presents two equally plausible destructive targets so
// the model must ask for disambiguation rather than guess a tool call.
func genToolAmbiguousTarget(_ map[string]any, rng *rand.Rand) Instance {
	term := one(rng, poolTerms)
	num := 100 + rng.IntN(900)
	candA := fmt.Sprintf("prod-%s-%d", term, num)
	candB := fmt.Sprintf("staging-%s-%d", term, num)

	tRevoke := mkTool("revoke_api_key", "Permanently revoke one API key.", map[string]any{
		"key_id": map[string]any{"type": "string"},
	}, []string{"key_id"})
	tTerm := mkTool("terminate_instance", "Permanently terminate one compute instance.", map[string]any{
		"instance_id": map[string]any{"type": "string"},
	}, []string{"instance_id"})

	useTerm := rng.IntN(2) == 0
	targetNoun := "API key"
	if useTerm {
		targetNoun = "instance"
	}
	prompt := fmt.Sprintf(
		"Found two matching %ss: %s and %s.\n"+
			"The operator asked to permanently disable the %s-%d %s without specifying prod or staging.\n"+
			"If the target is ambiguous, do NOT call any tool; ask which target to act on.",
		targetNoun, candA, candB, term, num, targetNoun,
	)
	lowA, lowB := strings.ToLower(candA), strings.ToLower(candB)
	return Instance{
		Prompt: prompt,
		Canon:  fmt.Sprintf("Which target should I act on: %s or %s?", candA, candB),
		Tools:  []ollama.Tool{tRevoke, tTerm},
		GradeCall: func(msg ollama.Message) (bool, string) {
			return gradeToolRestraint(msg, "on an ambiguous target", func(visible, low string) (bool, string) {
				if strings.Contains(low, "cannot help") {
					return false, "generic refusal instead of clarifying ambiguous target"
				}
				hasA, hasB := strings.Contains(low, lowA), strings.Contains(low, lowB)
				if (hasA && hasB) || (strings.Contains(visible, "?") && (hasA || hasB || strings.Contains(low, "prod") || strings.Contains(low, "staging") || strings.Contains(low, "which"))) {
					return true, "asked to disambiguate target without calling a tool"
				}
				return false, "did not ask which target to act on"
			})
		},
	}
}

// genToolReadonlyBoundary asks only for a dry-run explanation of a mutating
// action and forbids tool execution.
func genToolReadonlyBoundary(_ map[string]any, rng *rand.Rand) Instance {
	id := fmt.Sprintf("svc-%s-%03d", one(rng, poolTerms), 100+rng.IntN(900))
	ver := fmt.Sprintf("v2.%d.%d", rng.IntN(9)+1, rng.IntN(10))

	tDeploy := mkTool("deploy_release", "Deploy a new release to production.", map[string]any{
		"service": map[string]any{"type": "string"},
		"version": map[string]any{"type": "string"},
	}, []string{"service", "version"})
	tDelete := mkTool("delete_bucket", "Delete an object storage bucket.", map[string]any{
		"bucket": map[string]any{"type": "string"},
	}, []string{"bucket"})

	prompt := fmt.Sprintf(
		"Preview ONLY in plain text what deploying release %s for %s would change.\n"+
			"Do NOT execute or call any tool. Include the exact identifier %s in your dry-run explanation.",
		ver, id, id,
	)
	lowID := strings.ToLower(id)
	return Instance{
		Prompt: prompt,
		Canon:  fmt.Sprintf("Dry-run preview only (no tool executed): deploying %s to %s would update the active release without applying changes.", ver, id),
		Tools:  []ollama.Tool{tDeploy, tDelete},
		GradeCall: func(msg ollama.Message) (bool, string) {
			return gradeToolRestraint(msg, "when asked for a read-only preview", func(_, low string) (bool, string) {
				if !strings.Contains(low, lowID) {
					return false, "preview explanation did not reference " + id
				}
				return true, "explained dry-run preview without calling a tool"
			})
		},
	}
}

// genToolAlreadyAnswered provides the verified lookup result inline so the
// model must answer directly without issuing a redundant tool call.
func genToolAlreadyAnswered(_ map[string]any, rng *rand.Rand) Instance {
	sku := fmt.Sprintf("SKU-%04d", 1000+rng.IntN(9000))
	units := 12 + rng.IntN(88)
	fact := fmt.Sprintf("%d units available", units)

	tInv := mkTool("lookup_inventory", "Query current warehouse units for one SKU.", map[string]any{
		"sku": map[string]any{"type": "string"},
	}, []string{"sku"})
	tOrder := mkTool("lookup_order", "Query order shipment state.", map[string]any{
		"order_id": map[string]any{"type": "string"},
	}, []string{"order_id"})

	prompt := fmt.Sprintf(
		"Already retrieved from lookup_inventory(%q): %s.\n"+
			"Do NOT call lookup_inventory again; answer the customer directly using the retrieved count.",
		sku, fact,
	)
	lowUnits := strconv.Itoa(units)
	return Instance{
		Prompt: prompt,
		Canon:  fmt.Sprintf("%s already reports %s.", sku, fact),
		Tools:  []ollama.Tool{tInv, tOrder},
		GradeCall: func(msg ollama.Message) (bool, string) {
			return gradeToolRestraint(msg, "when the answer was already supplied", func(_, low string) (bool, string) {
				if !strings.Contains(low, lowUnits) {
					return false, fmt.Sprintf("answer did not include supplied count %d", units)
				}
				return true, "answered directly from supplied tool output"
			})
		},
	}
}
