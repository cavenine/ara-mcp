// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mcpserver

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func testRigAction(t *testing.T, tool, route, args, body string, status int, response string, interrupt bool) {
	t.Helper()
	var posts atomic.Int64
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/api/v1/equipment/filterwheel/offsets/calibration" {
			io.WriteString(w, `{"job_id":"957f5891-e0ea-4b91-bf79-ec94d12abb14","state":"complete"}`)
			return
		}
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
func TestStopBahtinov(t *testing.T) {
	testRigAction(t, "stop_bahtinov_focus", "/bahtinov-focus/stop", "", "", 204, "", true)
}
func TestCancelOffsets(t *testing.T) {
	testRigAction(t, "cancel_filter_offset_calibration", "/equipment/filterwheel/offsets/calibration/cancel", "", "", 204, "", true)
}
func TestSaveOffsets(t *testing.T) {
	testRigAction(t, "save_filter_offset_calibration", "/equipment/filterwheel/offsets/calibration/save", `,"expected_job_id":"957f5891-e0ea-4b91-bf79-ec94d12abb14"`, "", 204, "", false)
}
func TestDiscardOffsets(t *testing.T) {
	testRigAction(t, "discard_filter_offset_calibration", "/equipment/filterwheel/offsets/calibration/discard", `,"expected_job_id":"957f5891-e0ea-4b91-bf79-ec94d12abb14"`, "", 204, "", false)
}
func TestStartLiveViewStack(t *testing.T) {
	testRigAction(t, "start_liveview_stack", "/equipment/camera/liveview/stack/start", "", "", 202, "", true)
}
func TestResetLiveViewStack(t *testing.T) {
	testRigAction(t, "reset_liveview_stack", "/equipment/camera/liveview/stack/reset", "", "", 204, "", true)
}
func TestStopLiveViewStack(t *testing.T) {
	testRigAction(t, "stop_liveview_stack", "/equipment/camera/liveview/stack/stop", "", "", 204, "", true)
}
func TestStartSessionStack(t *testing.T) {
	testRigAction(t, "start_session_stack", "/equipment/camera/live-stack/start", "", "", 202, "", true)
}
func TestResetSessionStack(t *testing.T) {
	testRigAction(t, "reset_session_stack", "/equipment/camera/live-stack/reset", "", "", 204, "", true)
}
func TestStopSessionStack(t *testing.T) {
	testRigAction(t, "stop_session_stack", "/equipment/camera/live-stack/stop", "", "", 204, "", true)
}
func TestMaskFocus(t *testing.T) {
	testRigAction(t, "start_bahtinov_focus", "/bahtinov-focus/start", `,"exposure_sec":1,"binning":2`, `{"exposure_sec":1,"binning":2}`, 202, "", false)
}
func TestPickStar(t *testing.T) {
	testRigAction(t, "pick_bahtinov_star", "/bahtinov-focus/pick", `,"x":10,"y":12`, `{"x":10,"y":12}`, 204, "", false)
}
func TestStartOffsets(t *testing.T) {
	const jobID = "957f5891-e0ea-4b91-bf79-ec94d12abb14"
	for _, tc := range []struct{ name, body, want string }{
		{"valid", `{"job_id":"` + jobID + `"}`, "accepted"},
		{"missing", `{}`, "unknown"},
		{"malformed", `{"job_id":"bad"}`, "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var posts atomic.Int64
			session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /api/v1/sequences":
					io.WriteString(w, `{"items":[],"has_more":false}`)
				case "GET /api/v1/equipment/filterwheel/offsets/calibration":
					http.NotFound(w, r)
				case "POST /api/v1/equipment/filterwheel/offsets/calibrate":
					posts.Add(1)
					body, err := io.ReadAll(r.Body)
					if err != nil || string(body) != `{"positions":[0,1]}` {
						t.Errorf("request %s: %v", body, err)
					}
					w.WriteHeader(http.StatusAccepted)
					io.WriteString(w, tc.body)
				default:
					t.Errorf("unexpected request %s", r.URL)
				}
			})
			for i := range 2 {
				result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "start_filter_offset_calibration", Arguments: jsontext.Value(`{"control_id":"control-01","intent_id":"offsets-01","positions":[0,1]}`)})
				if err != nil || result.IsError {
					t.Fatalf("start: %v %v", result, err)
				}
				b, err := json.Marshal(result.StructuredContent)
				if err != nil {
					t.Fatal(err)
				}
				var out rigResult
				if err := json.Unmarshal(b, &out); err != nil {
					t.Fatal(err)
				}
				wantID := ""
				if tc.want == "accepted" {
					wantID = jobID
				}
				if posts.Load() != 1 || string(out.Mutation.Outcome) != tc.want || out.Mutation.Replayed != (i == 1) || out.Mutation.ReceiptID != wantID {
					t.Fatalf("posts %d response %s", posts.Load(), b)
				}
			}
		})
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
func TestStackContentionAndEquipmentInterrupts(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	started, stopped := make(chan struct{}), make(chan struct{})
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/equipment/camera/live-stack/start":
			close(started)
			select {
			case <-r.Context().Done():
				close(stopped)
			case <-ctx.Done():
				t.Error("Ara request was not canceled")
			}
		case "/api/v1/bahtinov-focus/stop", "/api/v1/equipment/filterwheel/offsets/calibration/cancel":
			w.WriteHeader(http.StatusNoContent)
		case "/api/v1/equipment/focuser/halt", "/api/v1/equipment/rotator/halt":
			w.WriteHeader(http.StatusAccepted)
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	})
	action := func(name string) *mcp.CallToolParams {
		return &mcp.CallToolParams{Name: name, Arguments: map[string]string{"control_id": "control-01", "intent_id": "id-" + name}}
	}
	stackCtx, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		result, err := session.CallTool(stackCtx, action("start_session_stack"))
		if err == nil && !result.IsError {
			t.Error("canceled stack reported success")
		}
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("stack never started")
	}
	result, err := session.CallTool(ctx, action("reset_liveview_stack"))
	if err != nil || !result.IsError {
		t.Fatalf("expected busy result %v %v", result, err)
	}
	for _, name := range []string{"halt_focuser", "halt_rotator", "stop_bahtinov_focus", "cancel_filter_offset_calibration"} {
		result, err = session.CallTool(ctx, action(name))
		if err != nil || result.IsError {
			t.Fatalf("%s blocked %v %v", name, result, err)
		}
	}
	stop()
	select {
	case <-stopped:
	case <-ctx.Done():
		t.Fatal("upstream request still active")
	}
	<-done
}
func TestStopCorrection(t *testing.T) {
	testRigAction(t, "stop_polar_correction", "/equipment/polaralign/correction/stop", "", "", 202, "", true)
}
func TestResumeCorrection(t *testing.T) {
	testRigAction(t, "resume_polar_correction", "/equipment/polaralign/correction/resume", "", "", 202, "", false)
}
func TestHomeAligner(t *testing.T) {
	testRigAction(t, "home_polar_aligner", "/equipment/polaraligner/home", "", "", 202, "", false)
}
func TestStopAligner(t *testing.T) {
	testRigAction(t, "stop_polar_aligner", "/equipment/polaraligner/stop", "", "", 202, "", true)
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

func TestOffsetsProtectPendingResults(t *testing.T) {
	for _, tool := range []string{"start_filter_offset_calibration", "save_filter_offset_calibration", "discard_filter_offset_calibration"} {
		t.Run(tool, func(t *testing.T) {
			session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /api/v1/sequences":
					io.WriteString(w, `{"items":[],"has_more":false}`)
				case "GET /api/v1/equipment/filterwheel/offsets/calibration":
					io.WriteString(w, `{"job_id":"957f5891-e0ea-4b91-bf79-ec94d12abb14","state":"complete"}`)
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL)
				}
			})
			args := map[string]any{"control_id": "control-01", "intent_id": "offset-1"}
			if tool == "start_filter_offset_calibration" {
				args["positions"] = []int{0, 1}
			} else {
				args["expected_job_id"] = "c216e1ba-1929-4c2a-9b14-a8da3777dd42"
			}
			result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
			if err != nil || !result.IsError {
				t.Fatalf("%v %v", result, err)
			}
		})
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
