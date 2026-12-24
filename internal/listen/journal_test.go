package listen

import (
	"errors"
	"strings"
	"testing"
)

func journalLine(pid, uid, comm, message string) string {
	return `{"_PID":"` + pid + `","_UID":"` + uid + `","_COMM":"` + comm + `","MESSAGE":"` + strings.ReplaceAll(message, `"`, `\"`) + `"}` + "\n"
}

const (
	journalConfig = `level=INFO msg="server config" env="map[LLAMA_ARG_FIT: OLLAMA_CONTEXT_LENGTH:4096 OLLAMA_FLASH_ATTENTION:false OLLAMA_KV_CACHE_TYPE:q8_0 OLLAMA_NUM_PARALLEL:1]"`
	journalListen = `level=INFO msg="Listening on 127.0.0.1:11434 (version 0.35.0)"`
	journalCPU    = `level=INFO msg="inference compute" id=cpu library=cpu`
)

func TestServiceLogBindsToTheLiveListener(t *testing.T) {
	ep := Endpoint{Host: "127.0.0.1", Port: 11434, Local: true}
	live := func(pid, uid int) bool { return pid == 20 && uid == 958 }
	old := journalLine("10", "958", "ollama", strings.Replace(journalConfig, "q8_0", "f16", 1)) + journalLine("10", "958", "ollama", journalListen)
	current := journalLine("20", "958", "ollama", journalConfig) + journalLine("20", "958", "ollama", journalListen) + journalLine("20", "958", "ollama", journalCPU)
	got, err := parseServiceLog([]byte(old+"not json\n"+current), ep, 958, live)
	if err != nil || got.PID != 20 || len(got.Compute) != 1 {
		t.Fatalf("service log = %+v, %v", got, err)
	}
	for key, want := range map[string]string{"OLLAMA_KV_CACHE_TYPE": "q8_0", "OLLAMA_NUM_PARALLEL": "1", "LLAMA_ARG_FIT": ""} {
		if value, ok := got.ConfigValue(key); !ok || value != want {
			t.Fatalf("%s = %q (%v), want %q", key, value, ok, want)
		}
	}
	if _, ok := got.ConfigValue("KV_CACHE_TYPE"); ok {
		t.Fatal("a key suffix matched a longer key")
	}
	for name, data := range map[string]string{
		"dead process":     old,
		"another user":     strings.ReplaceAll(current, `"958"`, `"1000"`),
		"another program":  strings.ReplaceAll(current, `"_COMM":"ollama"`, `"_COMM":"logger"`),
		"another port":     strings.ReplaceAll(current, ":11434 ", ":11435 "),
		"config missing":   journalLine("20", "958", "ollama", journalListen),
		"config elsewhere": journalLine("10", "958", "ollama", journalConfig) + journalLine("20", "958", "ollama", journalListen),
		"newest is dead":   current + old,
		"empty":            "",
		"oversized line":   current + strings.Repeat("x", maxJournalLine+1),
	} {
		if _, err := parseServiceLog([]byte(data), ep, 958, live); !errors.Is(err, ErrUnobserved) {
			t.Fatalf("%s: err = %v, want unobserved", name, err)
		}
	}
}
