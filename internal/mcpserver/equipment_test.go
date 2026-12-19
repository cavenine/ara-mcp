// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mcpserver

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestCaptureExposureUsesAraAndReturnsAcceptance(t *testing.T) {
	var dispatched int
	session, _ := sequenceSessionAt(t, "ec9c78a18c88629bcdbca36e9345b2766b322574", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/end-night/status":
			io.WriteString(w, `{"state":"idle","host_actions":[]}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences":
			_, _ = io.WriteString(w, `{"items":[],"next_cursor":null,"has_more":false}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/equipment/camera":
			_, _ = io.WriteString(w, `{"state":"connected","capabilities":{"min_exposure_sec":0.001,"max_exposure_sec":3600,"min_gain":0,"max_gain":10,"min_offset":0,"max_offset":10,"min_bin_x":1,"max_bin_x":4,"min_bin_y":1,"max_bin_y":4,"sensor_width":800,"sensor_height":600}}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/equipment/camera/exposure":
			dispatched++
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), `"image_type":"DARK"`) {
				t.Errorf("exposure type missing %s", b)
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{"frame_id":"frame-01","preview_url":"/frames/frame-01/preview","exposure_sec":2,"captured_at":"2026-10-05T00:00:00Z"}`)
		default:
			t.Errorf("unexpected Ara request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	invalid, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "capture_exposure",
		Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"capture-invalid","image_type":"DARKFLAT","exposure_sec":2,"bin_x":1,"bin_y":1}`),
	})
	if err != nil || !invalid.IsError || dispatched != 0 {
		t.Fatalf("DARKFLAT dispatched %d, err %v", dispatched, err)
	}
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "capture_exposure",
		Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"capture-01","image_type":"DARK","exposure_sec":2,"bin_x":1,"bin_y":1}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError || dispatched != 1 {
		t.Fatalf("capture_exposure result = %#v, Ara dispatches = %d", result, dispatched)
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"outcome":"accepted"`) || !strings.Contains(string(encoded), `"frame_id":"frame-01"`) || strings.Contains(string(encoded), `"outcome":"completed"`) {
		t.Fatalf("capture result = %s, want accepted receipt and frame ID", encoded)
	}
}

func TestCaptureExposureRejectsOutOfRangeExposureBeforeDispatch(t *testing.T) {
	var dispatched bool
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/exposure") {
			dispatched = true
		}
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences" {
			_, _ = io.WriteString(w, `{"items":[],"next_cursor":null,"has_more":false}`)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/equipment/camera" {
			_, _ = io.WriteString(w, `{"state":"connected","capabilities":{"min_exposure_sec":0.1,"max_exposure_sec":10,"min_bin_x":1,"max_bin_x":2,"min_bin_y":1,"max_bin_y":2,"sensor_width":800,"sensor_height":600}}`)
			return
		}
		http.NotFound(w, r)
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "capture_exposure",
		Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"capture-range-01","exposure_sec":20}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError || dispatched {
		t.Fatalf("out-of-range capture = %#v, dispatched = %t", result, dispatched)
	}
}

func TestManualEquipmentActionRejectsActiveSequence(t *testing.T) {
	var dispatched bool
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences":
			_, _ = io.WriteString(w, `{"items":[{"current_run_state":"paused"}],"next_cursor":null,"has_more":false}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/equipment/camera":
			_, _ = io.WriteString(w, `{"state":"connected","capabilities":{"min_exposure_sec":0.001,"max_exposure_sec":3600,"min_gain":0,"max_gain":10,"min_offset":0,"max_offset":10,"min_bin_x":1,"max_bin_x":4,"min_bin_y":1,"max_bin_y":4}}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/equipment/camera/exposure":
			dispatched = true
			w.WriteHeader(http.StatusAccepted)
		default:
			t.Errorf("unexpected Ara request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "capture_exposure",
		Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"capture-active-01","exposure_sec":2}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError || dispatched {
		t.Fatalf("active-run capture = %#v, dispatched = %t; want conflict without Ara action", result, dispatched)
	}
}

func TestCoolerActionReportsUnsupportedCapabilityWithoutDispatch(t *testing.T) {
	var dispatched bool
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences":
			_, _ = io.WriteString(w, `{"items":[],"next_cursor":null,"has_more":false}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/equipment/camera":
			_, _ = io.WriteString(w, `{"state":"connected","capabilities":{"has_cooler":false,"can_set_temperature":false}}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/equipment/camera/cooler":
			dispatched = true
			w.WriteHeader(http.StatusAccepted)
		default:
			t.Errorf("unexpected Ara request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "set_camera_cooler",
		Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"cooler-unsupported-01","enabled":true}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError || dispatched {
		t.Fatalf("unsupported cooler result = %#v, dispatched = %t", result, dispatched)
	}
	if len(result.Content) == 0 {
		t.Fatal("unsupported capability error omitted details")
	}
}

func TestCameraActionReportsDisconnectedDeviceWithoutDispatch(t *testing.T) {
	var dispatched bool
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences":
			_, _ = io.WriteString(w, `{"items":[],"next_cursor":null,"has_more":false}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/equipment/camera":
			http.NotFound(w, r)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/equipment/camera/cooler":
			dispatched = true
			w.WriteHeader(http.StatusAccepted)
		default:
			t.Errorf("unexpected Ara request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "set_camera_cooler",
		Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"cooler-disconnected-01","enabled":true}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError || dispatched || len(result.Content) == 0 {
		t.Fatalf("disconnected camera result = %#v, dispatched = %t", result, dispatched)
	}
}

func TestGuiderActionsUseAraRoutesAndReturnAcceptance(t *testing.T) {
	counts := map[string]int{}
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences":
			_, _ = io.WriteString(w, `{"items":[],"next_cursor":null,"has_more":false}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/equipment/guider":
			_, _ = io.WriteString(w, `{"state":"connected","runtime":{"state":"stopped"}}`)
		case r.Method == http.MethodPost && (r.URL.Path == "/api/v1/equipment/guider/start" || r.URL.Path == "/api/v1/equipment/guider/stop" || r.URL.Path == "/api/v1/equipment/guider/dither"):
			counts[r.URL.Path]++
			if r.URL.Path == "/api/v1/equipment/guider/dither" && r.URL.Query().Get("pixels") != "2.5" {
				t.Errorf("dither pixels = %q", r.URL.Query().Get("pixels"))
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{"operation_id":"guide-op-01","operation_type":"guider.`+strings.TrimPrefix(r.URL.Path, "/api/v1/equipment/guider/")+`","accepted_utc":"2026-10-05T00:00:00Z"}`)
		default:
			t.Errorf("unexpected Ara request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	calls := []struct{ name, args, route string }{
		{"start_guiding", `{"control_id":"control-01","intent_id":"guide-start-01"}`, "/api/v1/equipment/guider/start"},
		{"stop_guiding", `{"control_id":"control-01","intent_id":"guide-stop-01"}`, "/api/v1/equipment/guider/stop"},
		{"dither_guiding", `{"control_id":"control-01","intent_id":"guide-dither-01","pixels":2.5}`, "/api/v1/equipment/guider/dither"},
	}
	for _, call := range calls {
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: call.name, Arguments: json.RawMessage(call.args)})
		if err != nil {
			t.Fatal(err)
		}
		if result.IsError {
			t.Fatalf("%s result = %#v", call.name, result)
		}
		encoded, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(encoded), `"operation_type":"guider.`+strings.TrimPrefix(call.route, "/api/v1/equipment/guider/")+`"`) || !strings.Contains(string(encoded), `"outcome":"accepted"`) || !strings.Contains(string(encoded), `"receipt_id":"guide-op-01"`) {
			t.Errorf("%s result = %s, want accepted operation receipt", call.name, encoded)
		}
		if counts[call.route] != 1 {
			t.Errorf("requests to %s = %d, want 1", call.route, counts[call.route])
		}
	}
}

func TestEmergencyStopRequiresRungReport(t *testing.T) {
	const busy = `{"already_in_progress":true,"runs_aborted":0,"exposure_aborted":false,"guiding_stopped":false,"mount_stopped":false,"cooler_off":false,"flat_panel_light_off":false,"failed_rungs":[]}`
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"no content", 204, ""},
		{"empty", 200, ""},
		{"null", 200, "null"},
		{"missing flags", 200, `{"failed_rungs":[]}`},
		{"missing mount result", 200, `{"already_in_progress":false,"runs_aborted":0,"exposure_aborted":false,"guiding_stopped":false,"flat_panel_light_off":false,"failed_rungs":[]}`},
		{"accepted only", 202, busy},
		{"already running", 200, busy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls int
			session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			})
			for i := range 2 {
				result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "emergency_stop", Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"stop-1"}`)})
				if err != nil || result.IsError {
					t.Fatalf("call %v: %v", result, err)
				}
				b, err := json.Marshal(result.StructuredContent)
				if err != nil {
					t.Fatal(err)
				}
				if tc.status == 200 && tc.body == busy {
					if !strings.Contains(string(b), `"outcome":"unknown"`) || i == 0 && !strings.Contains(string(b), `"already_in_progress":true`) {
						t.Fatal(string(b))
					}
				} else if !strings.Contains(string(b), `"outcome":"unknown"`) || !strings.Contains(string(b), `"error_class":"invalid_upstream_response"`) || strings.Contains(string(b), `"emergency_stop":`) {
					t.Fatal(string(b))
				}
			}
			if calls != 1 {
				t.Fatalf("%d stop requests", calls)
			}
		})
	}
}

func TestEmergencyStopReturnsAraRungsAndReplaysWithoutRedispatch(t *testing.T) {
	var stops int
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/server/emergency-stop" {
			t.Errorf("unexpected Ara request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		stops++
		_, _ = io.WriteString(w, `{"already_in_progress":false,"runs_aborted":1,"exposure_aborted":true,"guiding_stopped":false,"mount_stopped":true,"cooler_off":false,"flat_panel_light_off":false,"failed_rungs":["cooler_off"]}`)
	})
	call := func() *mcp.CallToolResult {
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
			Name:      "emergency_stop",
			Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"emergency-01"}`),
		})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := call()
	firstJSON, err := json.Marshal(first.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(firstJSON), "park_requested") || !strings.Contains(string(firstJSON), `"mount_stopped":true`) || !strings.Contains(string(firstJSON), `"cooler_off":false`) || !strings.Contains(string(firstJSON), `"failed_rungs":["cooler_off"]`) || first.IsError || !strings.Contains(string(firstJSON), `"outcome":"completed"`) || !strings.Contains(string(firstJSON), `"runs_aborted":1`) {
		t.Fatalf("emergency stop = %s", firstJSON)
	}
	replayed := call()
	replayJSON, err := json.Marshal(replayed.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if replayed.IsError || !strings.Contains(string(replayJSON), `"replayed":true`) || strings.Contains(string(replayJSON), `"runs_aborted":1`) || stops != 1 {
		t.Fatalf("replayed emergency stop = %s, dispatches = %d", replayJSON, stops)
	}
}

func TestAraRefusal(t *testing.T) {
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		io.WriteString(w, `{"title":"mount","reason":"mount-position-unverified","position_unverified_reason":"pose_jump_in_session","home_is_sensor_search":false,"session_id":"secret"}`)
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "emergency_stop", Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"refused-01"}`)})
	if err != nil {
		t.Fatal(err)
	}
	msg, ok := result.Content[0].(*mcp.TextContent)
	if !ok || !result.IsError || !strings.Contains(msg.Text, "mount-position-unverified") || !strings.Contains(msg.Text, "pose_jump_in_session") || !strings.Contains(msg.Text, "home_is_sensor_search") || strings.Contains(msg.Text, "secret") {
		t.Fatalf("refusal = %+v", msg)
	}
}

func TestUnverifiedMount(t *testing.T) {
	for _, tool := range []string{"slew_telescope", "center_on_coordinates"} {
		session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/v1/equipment/telescope" {
				t.Errorf("unexpected %s", r.URL.Path)
				return
			}
			io.WriteString(w, `{"state":"connected","capabilities":{"can_slew":true},"runtime":{"position_unverified":true,"position_unverified_reason":"pose_jump_in_session"}}`)
		})
		args := json.RawMessage(`{"control_id":"control-01","intent_id":"move-01","right_ascension_hours":1,"declination_degrees":2}`)
		if tool == "center_on_coordinates" {
			args = json.RawMessage(`{"control_id":"control-01","intent_id":"move-01","ra_hours":1,"dec_degrees":2}`)
		}
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		msg, ok := result.Content[0].(*mcp.TextContent)
		if !result.IsError || !ok || !strings.Contains(msg.Text, "pose_jump_in_session") {
			t.Errorf("%s hold = %+v", tool, msg)
		}
	}
}

func TestLegacyGuiderReceipt(t *testing.T) {
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/sequences":
			io.WriteString(w, `{"items":[],"has_more":false}`)
		case "GET /api/v1/equipment/guider":
			io.WriteString(w, `{"state":"connected"}`)
		case "POST /api/v1/equipment/guider/start":
			w.WriteHeader(http.StatusAccepted)
			io.WriteString(w, `{"operation_id":"guide-old"}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
	})
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "start_guiding", Arguments: map[string]string{"control_id": "control-01", "intent_id": "guide-1"}})
	if err != nil || res.IsError {
		t.Fatalf("%v %v", res, err)
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil || !strings.Contains(string(b), `"receipt_id":"guide-old"`) || !strings.Contains(string(b), `"outcome":"accepted"`) || strings.Contains(string(b), "operation_type") {
		t.Fatalf("legacy receipt %s %v", b, err)
	}
}

func TestLegacyExposureType(t *testing.T) {
	posts := 0
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/sequences":
			io.WriteString(w, `{"items":[],"has_more":false}`)
		case "GET /api/v1/equipment/camera":
			io.WriteString(w, simulatedCameraStatus)
		case "POST /api/v1/equipment/camera/exposure":
			posts++
			b, _ := io.ReadAll(r.Body)
			if strings.Contains(string(b), "image_type") {
				t.Errorf("sent type to older Ara: %s", b)
			}
			w.WriteHeader(202)
			io.WriteString(w, `{"frame_id":"frame-01"}`)
		default:
			t.Errorf("unexpected %s", r.URL)
		}
	})
	for i, typ := range []string{"DARK", ""} {
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "capture_exposure", Arguments: map[string]any{"control_id": "control-01", "intent_id": "legacy-" + typ, "image_type": typ, "exposure_sec": 2}})
		if err != nil || result.IsError != (i == 0) || posts != i {
			t.Fatalf("legacy %v %v posts %d", result, err, posts)
		}
	}
}
