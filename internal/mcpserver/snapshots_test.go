// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mcpserver

import (
	"encoding/json/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"io"
	"net/http"
	"strings"
	"testing"
)

func testSnapshot(t *testing.T, name, path, body, want string) {
	t.Helper()
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.RequestURI() != "/api/v1"+path {
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
		io.WriteString(w, body)
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name})
	if err != nil || result.IsError {
		t.Fatalf("%s %v %v", name, result, err)
	}
	data, err := json.Marshal(result.StructuredContent)
	if err != nil || !strings.Contains(string(data), want) {
		t.Fatalf("%s returned %s, %v", name, data, err)
	}
}
func TestChecklist(t *testing.T) {
	testSnapshot(t, "get_preflight_checklist", "/preflight/today", `{"all_good":false,"items":[],"flips":[]}`, `"all_good":false`)
}
func TestMountVerification(t *testing.T) {
	testSnapshot(t, "get_mount_verification", "/equipment/telescope/verify-position-by-solve", `{"available":true}`, `"available":true`)
}
func TestEndNightStatus(t *testing.T) {
	testSnapshot(t, "get_end_night_status", "/end-night/status", `{"cancellable":false}`, `"cancellable":false`)
}
