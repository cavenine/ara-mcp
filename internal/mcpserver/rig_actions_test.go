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
func TestStopBahtinov(t *testing.T) {
	testRigAction(t, "stop_bahtinov_focus", "/bahtinov-focus/stop", "", "", 204, "", false)
}
func TestCancelOffsets(t *testing.T) {
	testRigAction(t, "cancel_filter_offset_calibration", "/equipment/filterwheel/offsets/calibration/cancel", "", "", 204, "", false)
}
func TestSaveOffsets(t *testing.T) {
	testRigAction(t, "save_filter_offset_calibration", "/equipment/filterwheel/offsets/calibration/save", "", "", 204, "", false)
}
func TestDiscardOffsets(t *testing.T) {
	testRigAction(t, "discard_filter_offset_calibration", "/equipment/filterwheel/offsets/calibration/discard", "", "", 204, "", false)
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
	testRigAction(t, "start_filter_offset_calibration", "/equipment/filterwheel/offsets/calibrate", `,"positions":[0,1]`, `{"positions":[0,1]}`, 202, `{"job_id":"job-1"}`, false)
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
	for _, name := range []string{"halt_focuser", "halt_rotator"} {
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
