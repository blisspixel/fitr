package mcp

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestToolDiscoveryExplainsRoleNames(t *testing.T) {
	var output bytes.Buffer
	if err := serve(t.Context(), io.NopCloser(strings.NewReader(testRequest("tools/list", "")+"\n")), &output, fixtureSource{}, "fixture"); err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Result struct {
			Tools []struct {
				Name, Title string
				InputSchema struct {
					Properties map[string]struct{ Description string }
				}
			}
		}
	}
	if err := json.Unmarshal(output.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"fitr_roles_list": "List roles", "fitr_role_status": "Role status", "fitr_role_review": "Review role"}
	if len(reply.Result.Tools) != len(want) {
		t.Fatalf("unexpected catalog: %s", output.Bytes())
	}
	for _, tool := range reply.Result.Tools {
		if title, ok := want[tool.Name]; !ok || tool.Title != title {
			t.Errorf("%s title = %q, want %q", tool.Name, tool.Title, title)
		}
		if tool.Name != "fitr_roles_list" {
			description := tool.InputSchema.Properties["role"].Description
			if !strings.Contains(description, "fitr_roles_list") || !strings.Contains(description, "name") || !strings.Contains(description, "path") {
				t.Errorf("%s role description must explain names from fitr_roles_list, not paths: %q", tool.Name, description)
			}
		}
	}
}
