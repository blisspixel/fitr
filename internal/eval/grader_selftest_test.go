package eval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/ollama"
)

func TestGraderEquivalenceAndNearMissJSONFamilies(t *testing.T) {
	s, err := LoadSpec()
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, cs := range s.Checks {
		if cs.Need != "structured_output" || cs.Family == "csv_strict" {
			continue
		}
		inst := Generate(cs, 42)
		var obj map[string]any
		if err := json.Unmarshal([]byte(inst.Canon), &obj); err != nil {
			continue
		}
		checked++
		// Equivalence 1: reordered JSON keys (RFC 8259 unordered object) + pretty whitespace + trailing newline.
		reordered := marshalReversedKeyOrder(t, obj)
		if ok, why := inst.Grade(reordered + "\n"); !ok {
			t.Errorf("%s rejected key-reordered canonical JSON: %s", cs.ID, why)
		}
		if ok, why := inst.Grade("  " + inst.Canon + "\n\n"); !ok {
			t.Errorf("%s rejected whitespace-padded canonical JSON: %s", cs.ID, why)
		}
		// Near-miss 1: mutate one field value (off-by-one number or altered string).
		mutated := mutateOneJSONField(t, obj)
		if ok, _ := inst.Grade(mutated); ok {
			t.Errorf("%s accepted mutated near-miss JSON: %s", cs.ID, mutated)
		}
		// Near-miss 2: duplicate JSON key must fail strict-JSON checks.
		dupKey := injectDuplicateKey(t, obj)
		if dupKey != "" {
			if ok, _ := inst.Grade(dupKey); ok {
				t.Errorf("%s accepted duplicate-key JSON: %s", cs.ID, dupKey)
			}
		}
	}
	if checked < 4 {
		t.Fatalf("expected at least 4 JSON structured_output specs, checked %d", checked)
	}
}

func TestGraderNearMissStrictKeysAndCSVAndOrder(t *testing.T) {
	s, err := LoadSpec()
	if err != nil {
		t.Fatal(err)
	}
	for _, cs := range s.Checks {
		inst := Generate(cs, 17)
		switch cs.Family {
		case "csv_strict":
			if ok, why := inst.Grade(inst.Canon + "\n"); !ok {
				t.Errorf("%s rejected trailing newline on canonical CSV: %s", cs.ID, why)
			}
			lines := strings.Split(strings.TrimSpace(inst.Canon), "\n")
			if len(lines) >= 3 {
				swapped := append([]string{lines[0], lines[2], lines[1]}, lines[3:]...)
				if ok, _ := inst.Grade(strings.Join(swapped, "\n")); ok && lines[1] != lines[2] {
					t.Errorf("%s accepted row-swapped CSV", cs.ID)
				}
			}
			if ok, _ := inst.Grade(inst.Canon + ",extra"); ok {
				t.Errorf("%s accepted CSV with extra trailing column", cs.ID)
			}
		case "json_schema":
			var obj map[string]any
			if err := json.Unmarshal([]byte(inst.Canon), &obj); err == nil {
				obj["unexpected_extra_key"] = true
				extraBytes, _ := json.Marshal(obj)
				if ok, _ := inst.Grade(string(extraBytes)); ok {
					t.Errorf("%s accepted extra key in strict schema mode", cs.ID)
				}
			}
		}
	}
}

func TestGraderNearMissToolChannelFamilies(t *testing.T) {
	s, err := LoadSpec()
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, cs := range s.Checks {
		inst := Generate(cs, 42)
		if !inst.UsesToolChannel() || cs.Need != "tool_calling" {
			continue
		}
		checked++
		name, rawArgs, found := strings.Cut(inst.Canon, " ")
		if !found {
			t.Fatalf("%s: unexpected canon %q", cs.ID, inst.Canon)
		}
		// Equivalence: reordered argument keys must still pass.
		var argObj map[string]any
		if err := json.Unmarshal([]byte(rawArgs), &argObj); err == nil {
			reordered := marshalReversedKeyOrder(t, argObj)
			msg := makeToolCallMsg(name, reordered)
			if ok, why := inst.GradeCall(msg); !ok {
				t.Errorf("%s rejected reordered tool-call arguments: %s", cs.ID, why)
			}
			// Near-miss: mutate one required argument value.
			mutated := mutateOneJSONField(t, argObj)
			if ok, _ := inst.GradeCall(makeToolCallMsg(name, mutated)); ok {
				t.Errorf("%s accepted mutated near-miss tool argument: %s", cs.ID, mutated)
			}
		}
		// Wrong tool name must fail.
		if ok, _ := inst.GradeCall(makeToolCallMsg("nonexistent_tool", `{}`)); ok {
			t.Errorf("%s accepted wrong tool name", cs.ID)
		}
		// Malformed arguments JSON must fail.
		if ok, _ := inst.GradeCall(makeToolCallMsg(name, `{not-json}`)); ok {
			t.Errorf("%s accepted malformed JSON arguments", cs.ID)
		}
		// Prose-channel tool call must fail.
		prose := ollama.Message{Content: `<tool_call>{"name":"` + name + `","arguments":{}}</tool_call>`}
		if ok, why := inst.GradeCall(prose); ok || !strings.Contains(why, string(failProseChannel)) {
			t.Errorf("%s prose-channel result: ok=%v why=%q", cs.ID, ok, why)
		}
	}
	if checked < 2 {
		t.Fatalf("expected at least 2 tool_calling specs, checked %d", checked)
	}
}

func makeToolCallMsg(name, args string) ollama.Message {
	msg := ollama.Message{Role: "assistant", ToolCalls: []ollama.ToolCall{{}}}
	msg.ToolCalls[0].Function.Name = name
	msg.ToolCalls[0].Function.Arguments = []byte(args)
	return msg
}

func TestUserTaskAcceptAndRejectExamplesPassAndStrip(t *testing.T) {
	dir := t.TempDir()
	raw := `{
  "id": "user_exact_tag",
  "kind": "check",
  "why": "verify exact tag output",
  "family": "static",
  "params": {
    "prompt": "Reply with READY_OK.",
    "grader": {"type": "contains", "expected": "READY_OK"}
  },
  "num_predict": 32,
  "accept": ["READY_OK", "Status: READY_OK\n"],
  "reject": ["ERROR", "not ready", ""]
}`
	if err := os.WriteFile(filepath.Join(dir, "tag.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	checks, err := LoadUserChecks(dir)
	if err != nil {
		t.Fatalf("valid user examples rejected: %v", err)
	}
	if len(checks) != 1 || len(checks[0].Accept) != 0 || len(checks[0].Reject) != 0 {
		t.Fatalf("examples must be stripped after load verification: %+v", checks)
	}
}

func TestUserTaskBadExamplesFailLoadNamingFile(t *testing.T) {
	cases := []struct {
		name    string
		file    string
		raw     string
		wantSub string
	}{
		{
			name: "failing accept example",
			file: "bad_accept.json",
			raw: `{
  "id": "user_bad_accept", "kind": "check", "why": "broken accept",
  "family": "static", "params": {"prompt": "Reply YES", "grader": {"type": "exact", "expected": "YES"}},
  "num_predict": 32, "accept": ["NO"]
}`,
			wantSub: "accept example 1",
		},
		{
			name: "passing reject example",
			file: "bad_reject.json",
			raw: `{
  "id": "user_bad_reject", "kind": "check", "why": "broken reject",
  "family": "static", "params": {"prompt": "Reply YES", "grader": {"type": "exact", "expected": "YES"}},
  "num_predict": 32, "reject": ["YES"]
}`,
			wantSub: "reject example 1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, tc.file), []byte(tc.raw), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := LoadUserChecks(dir)
			if err == nil || !strings.Contains(err.Error(), tc.file) || !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("err = %v, want hard error naming %s and %s", err, tc.file, tc.wantSub)
			}
		})
	}
}

func marshalReversedKeyOrder(t *testing.T, obj map[string]any) string {
	t.Helper()
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(keys)))
	var b strings.Builder
	b.WriteString("{\n")
	for i, k := range keys {
		kb, _ := json.Marshal(k)
		vb, _ := json.Marshal(obj[k])
		b.WriteString("  ")
		b.Write(kb)
		b.WriteString(" : ")
		b.Write(vb)
		if i+1 < len(keys) {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteByte('}')
	return b.String()
}

func mutateOneJSONField(t *testing.T, obj map[string]any) string {
	t.Helper()
	cp := make(map[string]any, len(obj))
	for k, v := range obj {
		cp[k] = v
	}
	keys := make([]string, 0, len(cp))
	for k := range cp {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		switch v := cp[k].(type) {
		case float64:
			cp[k] = v + 1
		case string:
			cp[k] = v + "_wrong"
		case bool:
			cp[k] = !v
		default:
			continue
		}
		b, err := json.Marshal(cp)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	b, _ := json.Marshal(cp)
	return string(b)
}

func injectDuplicateKey(t *testing.T, obj map[string]any) string {
	t.Helper()
	for k, v := range obj {
		kb, _ := json.Marshal(k)
		vb, _ := json.Marshal(v)
		base, _ := json.Marshal(obj)
		trimmed := strings.TrimSuffix(string(base), "}")
		return trimmed + "," + string(kb) + ":" + string(vb) + "}"
	}
	return ""
}
