package autoruntime

import "testing"

func TestModelShowThinkingControlsAreBoundedAndSealed(t *testing.T) {
	seal := func(thinking string) (string, error) {
		return ModelConfigurationSHA256([]byte(`{"model_info":{"a":1},"thinking":` + thinking + `}`))
	}
	first, err := seal(`{"values":[false,true],"default":true}`)
	if err != nil {
		t.Fatal(err)
	}
	second, err := seal(`{"values":["low","medium","high"],"default":"medium"}`)
	if err != nil || first == second {
		t.Fatalf("advertised controls left the digest unchanged: %v", err)
	}
	if _, err := seal(`{"values":[false],"default":false}`); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`null`, `[]`, `{}`, `{"values":[],"default":true}`, `{"values":[true]}`,
		`{"values":[true],"default":false}`, `{"values":[true,true],"default":true}`,
		`{"values":[1],"default":1}`, `{"values":[""],"default":""}`,
		`{"values":["a b"],"default":"a b"}`, `{"values":[true],"default":true,"budget":1}`,
		`{"values":["a","b","c","d","e","f","g","h","i"],"default":"a"}`,
		`{"values":["abcdefghijklmnopqrstuvwxyzabcdefg"],"default":"abcdefghijklmnopqrstuvwxyzabcdefg"}`,
	} {
		if _, err := seal(bad); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
