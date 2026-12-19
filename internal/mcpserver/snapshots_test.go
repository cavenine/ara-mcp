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
func TestAutofocusStepSize(t *testing.T) {
	testSnapshot(t, "get_autofocus_step_size", "/autofocus/step-size", `{"step_size":15}`, `"step_size":15`)
}
func TestBahtinovState(t *testing.T) {
	testSnapshot(t, "get_bahtinov_state", "/bahtinov-focus/state", `{"active":true}`, `"active":true`)
}
func TestFilterOffsetState(t *testing.T) {
	testSnapshot(t, "get_filter_offset_calibration", "/equipment/filterwheel/offsets/calibration", `{"state":"running"}`, `"state":"running"`)
}
func TestLiveViewStackStatus(t *testing.T) {
	testSnapshot(t, "get_liveview_stack", "/equipment/camera/liveview/stack", `{"enabled":true}`, `"enabled":true`)
}
func TestSessionStackStatus(t *testing.T) {
	testSnapshot(t, "get_session_stack", "/equipment/camera/live-stack", `{"enabled":true}`, `"enabled":true`)
}

func testPreview(t *testing.T, name, path string) {
	t.Helper()
	for _, status := range []int{200, 204, 500} {
		session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.URL.Path != "/api/v1"+path {
				t.Errorf("bad preview route %s", r.URL)
			}
			if name == "get_bahtinov_frame" {
				w.Header().Set("X-Frame-Seq", "42")
			}
			w.WriteHeader(status)
			if status == 200 {
				w.Write([]byte{255, 216, 255, 217})
			}
		})
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name})
		if err != nil || result.IsError != (status == 500) {
			t.Fatalf("%s response %v %v", name, result, err)
		}
		if status == 200 {
			if name == "get_bahtinov_frame" {
				b, _ := json.Marshal(result.StructuredContent)
				if !strings.Contains(string(b), `"frame_seq":42`) {
					t.Fatalf("missing frame identity %s", b)
				}
			}
			image, ok := result.Content[0].(*mcp.ImageContent)
			if !ok || image.MIMEType != "image/jpeg" {
				t.Fatal("missing JPEG")
			}
		}
		if status == 204 {
			b, _ := json.Marshal(result.StructuredContent)
			if !strings.Contains(string(b), `"available":false`) {
				t.Fatalf("no frame: %s", b)
			}
		}
	}
}
func TestMaskPreview(t *testing.T) { testPreview(t, "get_bahtinov_frame", "/bahtinov-focus/frame") }
func TestLiveViewPreview(t *testing.T) {
	testPreview(t, "get_liveview_stack_frame", "/equipment/camera/liveview/stack/frame")
}
func TestSessionPreview(t *testing.T) {
	testPreview(t, "get_session_stack_frame", "/equipment/camera/live-stack/frame")
}

func TestRejectOversizedPreview(t *testing.T) {
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "\xff\xd8"+strings.Repeat("a", 1<<20)+"\xff\xd9")
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_session_stack_frame"})
	if err != nil || !result.IsError {
		t.Fatal("expected oversized preview rejection")
	}
}
