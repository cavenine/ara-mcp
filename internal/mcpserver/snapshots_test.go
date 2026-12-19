// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mcpserver

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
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
func TestGuiderHistory(t *testing.T) {
	testSnapshot(t, "get_guider_history", "/equipment/guider/history", `{"steps":[]}`, `"steps":[]`)
}
func TestGuiderLive(t *testing.T) {
	testSnapshot(t, "get_guider_live", "/equipment/guider/live", `{"connected":false}`, `"connected":false`)
}
func TestGuiderCalibration(t *testing.T) {
	testSnapshot(t, "get_guider_calibration", "/equipment/guider/live/calibration", `{"steps":[]}`, `"steps":[]`)
}
func TestGuidingAssistant(t *testing.T) {
	testSnapshot(t, "get_guiding_assistant", "/equipment/guider/live/assistant", `{"state":"idle"}`, `"state":"idle"`)
}
func TestPolarAligner(t *testing.T) {
	testSnapshot(t, "get_polar_aligner", "/equipment/polaraligner", `{"present":false}`, `"present":false`)
}
func TestSavedTargets(t *testing.T) {
	testSnapshot(t, "get_saved_targets", "/profile/saved-targets", `{"targets":[]}`, `"targets":[]`)
}
func TestSkyModel(t *testing.T) {
	testSnapshot(t, "get_sky_model", "/planning/sky-model", `{"frames_considered":12}`, `"frames_considered":12`)
}
func TestTrackingCalibration(t *testing.T) {
	testSnapshot(t, "get_tracking_calibration", "/tracking/calibration", `{"ceiling_seconds":60}`, `"ceiling_seconds":60`)
}
func TestTrackingPrior(t *testing.T) {
	testSnapshot(t, "get_tracking_prior", "/tracking/prior", `{"seconds":null}`, `"seconds":null`)
}
func TestGuiderSettings(t *testing.T) {
	testSnapshot(t, "get_guider_settings", "/profile/guider-advanced", `{"multi_star_enabled":false}`, `"multi_star_enabled":false`)
}
func TestUnguidedSettings(t *testing.T) {
	testSnapshot(t, "get_unguided_settings", "/profile/unguided", `{"guard_enabled":true}`, `"guard_enabled":true`)
}
func TestSessionStats(t *testing.T) {
	testSnapshot(t, "get_session_statistics", "/stats/overview", `{"total_sessions":2}`, `"total_sessions":2`)
}

func testLookup(t *testing.T, name, method, uri string, args map[string]string, body, want string) {
	t.Helper()
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method || r.URL.RequestURI() != "/api/v1"+uri {
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
		io.WriteString(w, body)
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || result.IsError {
		t.Fatalf("%s %v %v", name, result, err)
	}
	b, err := json.Marshal(result.StructuredContent)
	if err != nil || !strings.Contains(string(b), want) || strings.Contains(string(b), "private") {
		t.Fatalf("%s: %s %v", name, b, err)
	}
}
func TestResiduals(t *testing.T) {
	testLookup(t, "get_guider_residuals", "GET", "/equipment/guider/pa-residuals", map[string]string{}, `[{"sample_seconds":7}]`, `"sample_seconds":7`)
}
func TestResolveTarget(t *testing.T) {
	testLookup(t, "resolve_target", "GET", "/targets/resolve?name=M+31", map[string]string{"name": "M 31"}, `{"status":"resolved","ra_deg":10.68}`, `"ra_deg":10.68`)
}
func TestStorageContents(t *testing.T) {
	testLookup(t, "get_storage_contents", "GET", "/storage/contents?uuid=ABCD-1234", map[string]string{"uuid": "ABCD-1234"}, `{"readable":true,"frames":3,"frames_not_copied":0,"path":"private"}`, `"frames_not_copied":0`)
}
func TestGearIdentity(t *testing.T) {
	testLookup(t, "get_equipment_identity", "GET", "/profile/equipment-identity", map[string]string{}, `{"devices":{"camera":{"name":"Sim","unique_id":"private"}}}`, `"name":"Sim"`)
}
func TestSolverAdvice(t *testing.T) {
	testLookup(t, "get_solver_recommendation", "POST", "/data-manager/solver-recommendation", map[string]string{}, `{"band":"wide"}`, `"band":"wide"`)
}
func TestAlbum(t *testing.T) {
	testLookup(t, "get_album_frames", "GET", "/stats/album-frames?since=2026-10-01T00%3A00%3A00Z", map[string]string{"since": "2026-10-01T00:00:00Z"}, `{"frames":[{"frame_id":"abc","profile_id":"private","ra_deg":42}],"total_lights":1}`, `"ra_deg":42`)
}

func TestSnapshotBoundsAndUnavailablePlans(t *testing.T) {
	const id = "7db1118d-57d9-4657-9779-8e1e619b12c4"
	plan := map[string]string{"sequence_id": id}
	album := map[string]string{"since": "2026-10-01T00:00:00Z"}
	for _, tc := range []struct {
		name, tool string
		args       map[string]string
		status     int
		body       string
	}{
		{"missing plan", "get_sequence_plan", plan, 404, `{"sequence_id":"` + id + `","targets":[]}`},
		{"oversize plan", "get_sequence_plan", plan, 200, `{"sequence_id":"` + id + `","targets":[],"name":"` + strings.Repeat("x", 2<<20) + `"}`},
		{"album byte limit", "get_album_frames", album, 200, `{"total_lights":0,"frames":[],"name":"` + strings.Repeat("x", 512<<10) + `"}`},
		{"album row limit", "get_album_frames", album, 200, `{"total_lights":501,"frames":[` + strings.Repeat("{},", 500) + `{}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			})
			result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil || !result.IsError {
				t.Fatalf("expected tool error for %s, transport error %v", tc.name, err)
			}
		})
	}
}
func TestActiveSequencePlan(t *testing.T) {
	const id = "7db1118d-57d9-4657-9779-8e1e619b12c4"
	testLookup(t, "get_sequence_plan", "GET", "/sequences/"+id+"/plan", map[string]string{"sequence_id": id}, `{"sequence_id":"`+id+`","run_id":"c216e1ba-1929-4c2a-9b14-a8da3777dd42","targets":[]}`, `"run_id":"c216e1ba-1929-4c2a-9b14-a8da3777dd42"`)
}
func TestAlbumRejectsInvalidSince(t *testing.T) {
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected %s", r.URL)
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_album_frames", Arguments: map[string]string{"since": "yesterday"}})
	if err != nil || !result.IsError {
		t.Fatalf("invalid timestamp: %v %v", result, err)
	}
}

func TestStorageContentsMissingCounts(t *testing.T) {
	for _, body := range []string{`{"readable":true,"frames":3}`, `{"readable":true,"frames":null,"frames_not_copied":0}`} {
		session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) })
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_storage_contents", Arguments: map[string]string{"uuid": "ABCD-1234"}})
		if err != nil || !res.IsError {
			t.Errorf("accepted incomplete storage counts %s: %v", body, err)
		}
	}
}

func TestAlbumIncomplete(t *testing.T) {
	for _, body := range []string{`{"frames":[]}`, `{"frames":null,"total_lights":0}`, `{"frames":[{"frame_id":"a"}],"total_lights":0}`} {
		session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) })
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_album_frames", Arguments: map[string]string{"since": "2026-10-01T00:00:00Z"}})
		if err != nil || !res.IsError {
			t.Errorf("accepted incomplete album %s: %v", body, err)
		}
	}
}
