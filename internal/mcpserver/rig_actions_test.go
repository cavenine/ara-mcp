// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mcpserver

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func testRigAction(t *testing.T, tool, route, args, body string, status int, response string, interrupt bool) {
	t.Helper()
	var posts atomic.Int64
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && tool == "end_night" && r.URL.Path == "/api/v1/end-night/status" {
			io.WriteString(w, `{"state":"idle","host_actions":[]}`)
			return
		}
		if r.Method == "GET" && tool == "set_tracking_rate" && r.URL.Path == "/api/v1/equipment/telescope" {
			io.WriteString(w, `{"state":"connected","capabilities":{"supported_sidereal_rates":["Lunar"]}}`)
			return
		}
		if r.Method == "GET" && tool == "set_dome_follow" && r.URL.Path == "/api/v1/equipment/dome" {
			io.WriteString(w, `{"state":"connected","capabilities":{"can_set_azimuth":true}}`)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/api/v1/sequences" && !interrupt {
			io.WriteString(w, `{"items":[],"has_more":false}`)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/api/v1"+route {
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			http.NotFound(w, r)
			return
		}
		posts.Add(1)
		b, _ := io.ReadAll(r.Body)
		if string(b) != body {
			t.Errorf("sent %s, want %s", b, body)
		}
		w.WriteHeader(status)
		if response != "" {
			io.WriteString(w, response)
		}
	})
	for i := range 2 {
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: jsontext.Value(`{"control_id":"control-01","intent_id":"rig-01"` + args + `}`)})
		if err != nil || result.IsError {
			t.Fatalf("%s %v, %v", tool, result, err)
		}
		b, _ := json.Marshal(result.StructuredContent)
		want := "completed"
		if status == 202 {
			want = "accepted"
		}
		if !strings.Contains(string(b), `"outcome":"`+want+`"`) || posts.Load() != 1 || i == 1 && !strings.Contains(string(b), `"replayed":true`) {
			t.Fatalf("%s calls %d, result %s", tool, posts.Load(), b)
		}
	}
}
func TestVerifyMount(t *testing.T) {
	testRigAction(t, "verify_mount_position", "/equipment/telescope/verify-position-by-solve", "", "", 200, `{"outcome":"trusted"}`, false)
}
func TestHaltFocuser(t *testing.T) {
	testRigAction(t, "halt_focuser", "/equipment/focuser/halt", "", "", 202, "", true)
}
func TestHaltRotator(t *testing.T) {
	testRigAction(t, "halt_rotator", "/equipment/rotator/halt", "", "", 202, "", true)
}
func TestCancelEndNight(t *testing.T) {
	testRigAction(t, "cancel_end_night", "/end-night/cancel", "", "", 200, `{"state":"running"}`, true)
}
func TestEndNight(t *testing.T) {
	testRigAction(t, "end_night", "/end-night", `,"mount":"leave"`, `{"shut_down_host":false,"mount":"leave","restart_host":false}`, 202, `{"state":"running"}`, false)
}
func TestInstalledFilter(t *testing.T) {
	testRigAction(t, "confirm_installed_filter", "/equipment/filterwheel/installed", `,"position":0,"operator_confirmed":true`, `{"position":0}`, 204, "", true)
}
func TestCancelFilterSwap(t *testing.T) {
	testRigAction(t, "cancel_filter_swap", "/equipment/filterwheel/swap/cancel", "", "", 204, "", true)
}
func TestTrackingRate(t *testing.T) {
	testRigAction(t, "set_tracking_rate", "/equipment/telescope/trackingrate", `,"rate":"Lunar"`, `{"rate":"Lunar"}`, 202, "", false)
}
func TestDomeFollow(t *testing.T) {
	testRigAction(t, "set_dome_follow", "/equipment/dome/follow", `,"enabled":true`, `{"enabled":true}`, 200, `{"enabled":true}`, false)
}

func TestEndNightRefusesLegacyDaemon(t *testing.T) {
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/sequences":
			io.WriteString(w, `{"items":[],"has_more":false}`)
		case "GET /api/v1/end-night/status":
			io.WriteString(w, `{"state":"idle"}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "end_night", Arguments: jsontext.Value(`{"control_id":"control-01","intent_id":"end-01","mount":"leave"}`)})
	if err != nil || !result.IsError {
		t.Fatalf("legacy status result %v %v", result, err)
	}
}
