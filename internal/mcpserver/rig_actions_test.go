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
		if r.Method == "GET" && r.URL.Path == "/api/v1/equipment/filterwheel" {
			io.WriteString(w, `{"state":"connected","manual":true,"runtime":{"state":"awaiting_user","pending_slot":0}}`)
			return
		}
		if r.Method == "GET" && tool == "cancel_end_night" && r.URL.Path == "/api/v1/end-night/status" {
			io.WriteString(w, `{"state":"running","run_id":"957f5891-e0ea-4b91-bf79-ec94d12abb14"}`)
			return
		}
		if r.Method == "GET" && tool == "end_night" && r.URL.Path == "/api/v1/end-night/status" {
			io.WriteString(w, `{"state":"idle","host_actions":[]}`)
			return
		}
		if r.Method == "GET" && tool == "set_tracking_rate" && r.URL.Path == "/api/v1/equipment/telescope" {
			io.WriteString(w, `{"state":"connected","capabilities":{"supported_sidereal_rates":["Lunar"]}}`)
			return
		}
		if body != `{"enabled":false}` && r.Method == "GET" && tool == "set_dome_follow" && r.URL.Path == "/api/v1/equipment/dome" {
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
		if tool == "end_night" && !strings.Contains(string(b), `"receipt_id":"957f5891-e0ea-4b91-bf79-ec94d12abb14"`) {
			t.Fatalf("lost end-night run: %s", b)
		}
		if tool == "verify_mount_position" && i == 1 && !strings.Contains(string(b), `"solve_outcome":"mismatch"`) {
			t.Fatalf("lost solve verdict %s", b)
		}
		want := "completed"
		if status == 202 || tool == "cancel_end_night" {
			want = "accepted"
		}
		if !strings.Contains(string(b), `"outcome":"`+want+`"`) || posts.Load() != 1 || i == 1 && !strings.Contains(string(b), `"replayed":true`) {
			t.Fatalf("%s calls %d, result %s", tool, posts.Load(), b)
		}
	}
}
func TestVerifyMount(t *testing.T) {
	testRigAction(t, "verify_mount_position", "/equipment/telescope/verify-position-by-solve", "", "", 200, `{"outcome":"mismatch"}`, false)
}
func TestHaltFocuser(t *testing.T) {
	testRigAction(t, "halt_focuser", "/equipment/focuser/halt", "", "", 202, "", true)
}
func TestHaltRotator(t *testing.T) {
	testRigAction(t, "halt_rotator", "/equipment/rotator/halt", "", "", 202, "", true)
}
func TestCancelEndNight(t *testing.T) {
	testRigAction(t, "cancel_end_night", "/end-night/cancel", `,"expected_run_id":"957f5891-e0ea-4b91-bf79-ec94d12abb14"`, "", 200, `{"state":"running","cancel_requested":true,"run_id":"957f5891-e0ea-4b91-bf79-ec94d12abb14"}`, true)
}
func TestEndNight(t *testing.T) {
	testRigAction(t, "end_night", "/end-night", `,"mount":"leave"`, `{"shut_down_host":false,"mount":"leave","restart_host":false}`, 202, `{"state":"running","run_id":"957f5891-e0ea-4b91-bf79-ec94d12abb14"}`, false)
}
func TestInstalledFilter(t *testing.T) {
	testRigAction(t, "confirm_installed_filter", "/equipment/filterwheel/installed", `,"position":0,"operator_confirmed":true`, `{"position":0}`, 204, "", false)
}
func TestCancelFilterSwap(t *testing.T) {
	testRigAction(t, "cancel_filter_swap", "/equipment/filterwheel/swap/cancel", `,"position":0`, "", 204, "", false)
}
func TestTrackingRate(t *testing.T) {
	testRigAction(t, "set_tracking_rate", "/equipment/telescope/trackingrate", `,"rate":"Lunar"`, `{"rate":"Lunar"}`, 202, "", false)
}
func TestDomeFollow(t *testing.T) {
	testRigAction(t, "set_dome_follow", "/equipment/dome/follow", `,"enabled":true`, `{"enabled":true}`, 200, `{"enabled":true}`, false)
	testRigAction(t, "set_dome_follow", "/equipment/dome/follow", `,"enabled":false`, `{"enabled":false}`, 200, `{"enabled":false}`, false)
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

func TestRotatorHaltObservation(t *testing.T) {
	var posts atomic.Int64
	var reads atomic.Int64
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/v1/equipment/rotator/halt":
			posts.Add(1)
			w.WriteHeader(http.StatusAccepted)
		case "GET /api/v1/equipment/rotator":
			if reads.Add(1) == 1 {
				io.WriteString(w, `{"state":"connected","runtime":{"state":"moving","mechanical_angle_deg":10}}`)
			} else {
				http.NotFound(w, r)
			}
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	})
	halt := &mcp.CallToolParams{Name: "halt_rotator", Arguments: rigIDs{ControlID: "control-01", IntentID: "halt-01"}}
	for i := range 2 {
		result, err := session.CallTool(t.Context(), halt)
		if err != nil || result.IsError {
			t.Fatalf("halt: %v %v", result, err)
		}
		b, err := json.Marshal(result.StructuredContent)
		if err != nil || !strings.Contains(string(b), `"outcome":"accepted"`) || posts.Load() != 1 {
			t.Fatalf("halt %s, posts %d", b, posts.Load())
		}
		status, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_rotator_status"})
		if err != nil || status.IsError != (i == 1) {
			t.Fatalf("observation: %v %v", status, err)
		}
		if i == 0 {
			b, err = json.Marshal(status.StructuredContent)
			if err != nil || !strings.Contains(string(b), `"state":"moving"`) {
				t.Fatalf("status %s", b)
			}
		}
	}
}

func TestEndNightLosesControlDuringStatus(t *testing.T) {
	var control *ControlManager
	session, _, manager := sequenceSessionWithControl(t, "build-01", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/sequences":
			io.WriteString(w, `{"items":[],"has_more":false}`)
		case "GET /api/v1/end-night/status":
			control.mu.Lock()
			control.phase = "reconnecting"
			control.mu.Unlock()
			io.WriteString(w, `{"state":"idle","host_actions":[]}`)
		default:
			t.Errorf("unexpected %s %s after ownership loss", r.Method, r.URL)
		}
	})
	control = manager
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "end_night", Arguments: jsontext.Value(`{"control_id":"control-01","intent_id":"end-01","mount":"leave"}`)})
	if err != nil || !res.IsError {
		t.Fatalf("end night %v %v", res, err)
	}
}

func TestManualSwapRunBinding(t *testing.T) {
	const id = "7db1118d-57d9-4657-9779-8e1e619b12c4"
	const run = "c216e1ba-1929-4c2a-9b14-a8da3777dd42"
	for _, tool := range []string{"confirm_installed_filter", "cancel_filter_swap"} {
		for _, tc := range []struct {
			name, expected, pending string
			ok                      bool
		}{
			{"no run ID", "", "1", false}, {"stale", id, "1", false}, {"no prompt", run, "null", false}, {"wrong slot", run, "2", false}, {"matching", run, "1", true},
		} {
			t.Run(tool+"/"+tc.name, func(t *testing.T) {
				var posts atomic.Int64
				session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
					switch r.Method + " " + r.URL.Path {
					case "GET /api/v1/sequences":
						io.WriteString(w, `{"items":[{"id":"`+id+`","current_run_state":"running"}],"has_more":false}`)
					case "GET /api/v1/sequences/" + id + "/state":
						io.WriteString(w, `{"sequence_id":"`+id+`","run_id":"`+run+`","state":"running"}`)
					case "GET /api/v1/equipment/filterwheel":
						io.WriteString(w, `{"state":"connected","manual":true,"runtime":{"state":"awaiting_user","pending_slot":`+tc.pending+`}}`)
					case "POST /api/v1/equipment/filterwheel/installed", "POST /api/v1/equipment/filterwheel/swap/cancel":
						posts.Add(1)
						w.WriteHeader(204)
					default:
						t.Errorf("unexpected %s", r.URL)
					}
				})
				args := map[string]any{"control_id": "control-01", "intent_id": "swap-01", "position": 1}
				if tc.expected != "" {
					args["sequence_id"] = id
					args["expected_run_id"] = tc.expected
				}
				if tool == "confirm_installed_filter" {
					args["operator_confirmed"] = true
				}
				res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
				if err != nil || res.IsError == tc.ok || (posts.Load() == 1) != tc.ok {
					t.Fatalf("posts %d result %v %v", posts.Load(), res, err)
				}
			})
		}
	}
}

func TestEndNightGuardsEquipment(t *testing.T) {
	state := "idle"
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/sequences":
			io.WriteString(w, `{"items":[],"has_more":false}`)
		case "GET /api/v1/end-night/status":
			io.WriteString(w, `{"state":"`+state+`","run_id":"957f5891-e0ea-4b91-bf79-ec94d12abb14","host_actions":[]}`)
		case "POST /api/v1/end-night":
			state = "running"
			w.WriteHeader(202)
			io.WriteString(w, `{"state":"running","run_id":"957f5891-e0ea-4b91-bf79-ec94d12abb14"}`)
		case "POST /api/v1/end-night/cancel":
			state = "cancelled"
			io.WriteString(w, `{"state":"cancelled","cancel_requested":true,"run_id":"957f5891-e0ea-4b91-bf79-ec94d12abb14"}`)
		case "POST /api/v1/equipment/telescope/verify-position-by-solve":
			if state == "running" {
				t.Error("dispatched during End Night")
			}
			io.WriteString(w, `{"outcome":"trusted"}`)
		default:
			t.Errorf("unexpected %s", r.URL)
		}
	})
	for _, tc := range []struct {
		tool, id, args string
		blocked        bool
	}{
		{"end_night", "end-01", `,"mount":"leave"`, false},
		{"verify_mount_position", "solve-01", "", true},
		{"confirm_installed_filter", "filter-01", `,"position":0,"operator_confirmed":true`, true},
		{"start_sequence", "start-01", `,"sequence_id":"7db1118d-57d9-4657-9779-8e1e619b12c4"`, true},
		{"cancel_end_night", "cancel-old", `,"expected_run_id":"967f5891-e0ea-4b91-bf79-ec94d12abb14"`, true},
		{"cancel_end_night", "cancel-01", `,"expected_run_id":"957f5891-e0ea-4b91-bf79-ec94d12abb14"`, false},
		{"verify_mount_position", "solve-02", "", false},
	} {
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.tool, Arguments: jsontext.Value(`{"control_id":"control-01","intent_id":"` + tc.id + `"` + tc.args + `}`)})
		if err != nil || res.IsError != tc.blocked {
			t.Errorf("%s: %v %v", tc.tool, res, err)
		}
	}
}

func TestRestartDuringEndNight(t *testing.T) {
	session, _ := sequenceSessionAt(t, "ec9c78a18c88629bcdbca36e9345b2766b322574", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/end-night/status":
			io.WriteString(w, `{"state":"running","host_actions":[]}`)
		case "GET /api/v1/sequences":
			io.WriteString(w, `{"items":[],"has_more":false}`)
		default:
			t.Errorf("unexpected %s", r.URL)
		}
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "set_camera_cooler", Arguments: jsontext.Value(`{"control_id":"control-01","intent_id":"cool-01","enabled":true}`)})
	if err != nil || !result.IsError {
		t.Fatalf("cooler during shutdown: %v %v", result, err)
	}
}

func TestEndNightCancellationTooLate(t *testing.T) {
	const run = "957f5891-e0ea-4b91-bf79-ec94d12abb14"
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/end-night/status":
			io.WriteString(w, `{"state":"running","run_id":"`+run+`"}`)
		case "POST /api/v1/end-night/cancel":
			io.WriteString(w, `{"state":"complete","cancel_requested":false,"run_id":"`+run+`"}`)
		default:
			t.Errorf("unexpected %s", r.URL)
		}
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "cancel_end_night", Arguments: jsontext.Value(`{"control_id":"control-01","intent_id":"late-01","expected_run_id":"` + run + `"}`)})
	if err != nil || !result.IsError {
		t.Fatalf("late cancellation: %v %v", result, err)
	}
}
