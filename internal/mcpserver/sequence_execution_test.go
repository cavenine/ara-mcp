// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cavenine/ara-mcp/internal/ara"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const simulatedCameraStatus = `{"state":"connected","capabilities":{"min_exposure_sec":0.001,"max_exposure_sec":3600,"min_gain":0,"max_gain":0,"min_offset":0,"max_offset":0,"min_bin_x":1,"max_bin_x":4,"min_bin_y":1,"max_bin_y":4}}`

func TestGetSequenceStateReturnsAraObservation(t *testing.T) {
	const (
		sequenceID = "7db1118d-57d9-4657-9779-8e1e619b12c4"
		state      = `{"sequence_id":"` + sequenceID + `","run_id":"run-01","state":"running","current_instruction_index":2,"instructions_completed":1,"instructions_total":4,"frames_captured":1}`
	)
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/sequences/"+sequenceID+"/state" {
			t.Errorf("request = %s %s, want sequence state GET", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, state)
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "get_sequence_state",
		Arguments: json.RawMessage(`{"sequence_id":"` + sequenceID + `"}`),
	})
	if err != nil || result.IsError {
		t.Fatalf("get_sequence_state = %#v, error = %v", result, err)
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(state), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("state = %s, want Ara observation %s", encoded, state)
	}
}

func TestStartSequencePreflightsAndReturnsAcceptedState(t *testing.T) {
	const (
		sequenceID = "7db1118d-57d9-4657-9779-8e1e619b12c4"
		body       = `{"schemaVersion":"openastroara-sequence-v1","$type":"OpenAstroAra.Sequencer.Container.SequentialContainer, OpenAstroAra.Sequencer","Items":{"$values":[{"$type":"NINA.Sequencer.SequenceItem.Imaging.TakeExposure, NINA.Sequencer","ErrorBehavior":2,"ExposureTime":30}]}}`
		detail     = `{"id":"` + sequenceID + `","body":` + body + `}`
	)
	var starts atomic.Int64
	var runCompleted atomic.Bool
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences":
			_, _ = io.WriteString(w, `{"items":[],"next_cursor":null,"has_more":false}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences/"+sequenceID:
			_, _ = io.WriteString(w, detail)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sequences/validate":
			_, _ = io.WriteString(w, `{"valid":true}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/equipment/camera":
			_, _ = io.WriteString(w, simulatedCameraStatus)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sequences/"+sequenceID+"/start":
			starts.Add(1)
			if got, err := io.ReadAll(r.Body); err != nil || !bytes.Contains(got, []byte(`"dry_run":false`)) {
				t.Errorf("start body = %s, error = %v; want dry_run false", got, err)
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{"operation_id":"receipt-01"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences/"+sequenceID+"/state":
			state := "starting"
			if runCompleted.Load() {
				state = "completed"
			}
			_, _ = io.WriteString(w, `{"sequence_id":"`+sequenceID+`","run_id":"`+sequenceID+`","state":"`+state+`"}`)
		default:
			t.Errorf("unexpected Ara request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "start_sequence",
		Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"start-intent-01","sequence_id":"` + sequenceID + `"}`),
	})
	if err != nil || result.IsError {
		t.Fatalf("start_sequence = %#v, error = %v", result, err)
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(encoded, []byte(`"outcome":"accepted"`)) || !bytes.Contains(encoded, []byte(`"state":"starting"`)) ||
		!bytes.Contains(encoded, []byte(`"receipt_id":"receipt-01"`)) || starts.Load() != 1 {
		t.Fatalf("start_sequence result = %s, Ara starts = %d; want accepted receipt and observed starting state", encoded, starts.Load())
	}
	if strings.Contains(strings.ToLower(string(encoded)), "completed") {
		t.Fatalf("accepted start was reported as completed: %s", encoded)
	}
	runCompleted.Store(true)
	replayed, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "start_sequence",
		Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"start-intent-01","sequence_id":"` + sequenceID + `"}`),
	})
	if err != nil || replayed.IsError {
		t.Fatalf("replayed start_sequence = %#v, error = %v", replayed, err)
	}
	replayBody, err := json.Marshal(replayed.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if starts.Load() != 1 || !bytes.Contains(replayBody, []byte(`"replayed":true`)) || !bytes.Contains(replayBody, []byte(`"state":"completed"`)) {
		t.Fatalf("replayed terminal start = %s, Ara start requests = %d; want receipt replay without redispatch", replayBody, starts.Load())
	}
}

func TestRunControlUsesExpectedRunIDAndReportsObservedState(t *testing.T) {
	const (
		sequenceID = "7db1118d-57d9-4657-9779-8e1e619b12c4"
		runID      = "c216e1ba-1929-4c2a-9b14-a8da3777dd42"
	)
	var pauses atomic.Int64
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences/"+sequenceID+"/state":
			_, _ = io.WriteString(w, `{"sequence_id":"`+sequenceID+`","run_id":"`+runID+`","state":"paused","instructions_completed":1,"instructions_total":3}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sequences/"+sequenceID+"/pause":
			pauses.Add(1)
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{"operation_id":"pause-receipt"}`)
		default:
			t.Errorf("unexpected Ara request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "pause_sequence",
		Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"pause-intent-01","sequence_id":"` + sequenceID + `","expected_run_id":"` + runID + `"}`),
	})
	if err != nil || result.IsError {
		t.Fatalf("pause_sequence = %#v, error = %v", result, err)
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if pauses.Load() != 1 || !bytes.Contains(encoded, []byte(`"outcome":"accepted"`)) || !bytes.Contains(encoded, []byte(`"state":"paused"`)) {
		t.Fatalf("pause result = %s, Ara pause requests = %d", encoded, pauses.Load())
	}
}

func TestRunControlRejectsStaleRunIDBeforeDispatch(t *testing.T) {
	const (
		sequenceID = "7db1118d-57d9-4657-9779-8e1e619b12c4"
		currentRun = "c216e1ba-1929-4c2a-9b14-a8da3777dd42"
	)
	var dispatched atomic.Bool
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences/"+sequenceID+"/state" {
			_, _ = io.WriteString(w, `{"sequence_id":"`+sequenceID+`","run_id":"`+currentRun+`","state":"running"}`)
			return
		}
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/v1/sequences/"+sequenceID+"/") {
			dispatched.Store(true)
		}
		t.Errorf("unexpected Ara request: %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "stop_sequence",
		Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"stale-stop-01","sequence_id":"` + sequenceID + `","expected_run_id":"7db1118d-57d9-4657-9779-8e1e619b12c5"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError || dispatched.Load() {
		t.Fatalf("stop result = %#v, Ara dispatched = %t; want stale-run rejection before dispatch", result, dispatched.Load())
	}
}

func TestStartSequenceRejectsDisconnectedCameraAndActiveOtherRun(t *testing.T) {
	const (
		sequenceID = "7db1118d-57d9-4657-9779-8e1e619b12c4"
		body       = `{"schemaVersion":"openastroara-sequence-v1","$type":"OpenAstroAra.Sequencer.Container.SequentialContainer, OpenAstroAra.Sequencer","Items":{"$values":[{"$type":"NINA.Sequencer.SequenceItem.Imaging.TakeExposure, NINA.Sequencer","ErrorBehavior":2,"ExposureTime":30}]}}`
	)
	for _, test := range []struct {
		name         string
		cameraStatus string
		sequenceList string
	}{
		{name: "camera disconnected", cameraStatus: `{"connected":false}`, sequenceList: `{"items":[],"next_cursor":null,"has_more":false}`},
		{name: "another run active", cameraStatus: simulatedCameraStatus, sequenceList: `{"items":[{"id":"another-sequence","current_run_state":"running"}],"next_cursor":null,"has_more":false}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			var starts atomic.Int64
			session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences":
					_, _ = io.WriteString(w, test.sequenceList)
				case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences/"+sequenceID:
					_, _ = io.WriteString(w, `{"id":"`+sequenceID+`","body":`+body+`}`)
				case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sequences/validate":
					_, _ = io.WriteString(w, `{"valid":true}`)
				case r.Method == http.MethodGet && r.URL.Path == "/api/v1/equipment/camera":
					_, _ = io.WriteString(w, test.cameraStatus)
				case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sequences/"+sequenceID+"/start":
					starts.Add(1)
					w.WriteHeader(http.StatusAccepted)
				default:
					t.Errorf("unexpected Ara request: %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			})
			result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
				Name:      "start_sequence",
				Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"rejected-start-01","sequence_id":"` + sequenceID + `"}`),
			})
			if err != nil {
				t.Fatal(err)
			}
			if !result.IsError || starts.Load() != 0 {
				t.Fatalf("start result = %#v, start dispatches = %d; want preflight rejection", result, starts.Load())
			}
		})
	}
}

func TestStartSequenceRejectsFilterSlotMismatch(t *testing.T) {
	const sequenceID = "7db1118d-57d9-4657-9779-8e1e619b12c4"
	tests := []struct {
		name       string
		filterName string
		position   int
		labels     string
		slots      string
	}{
		{name: "profile label mismatch", filterName: "L", position: 0, labels: `{"labels":["R"]}`, slots: `{"state":"connected","slots":[{"position":0,"name":"Red"}]}`},
		{name: "physical slot unavailable", filterName: "R", position: 1, labels: `{"labels":["L","R"]}`, slots: `{"state":"connected","slots":[{"position":0,"name":"Red"}]}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			body := fmt.Sprintf(`{"schemaVersion":"openastroara-sequence-v1","$type":"%s","Items":{"$values":[{"$type":"%s","Filter":{"_name":%q,"_position":%d}},{"$type":"%s","ErrorBehavior":2,"ExposureTime":30}]}}`,
				sequentialContainerType, switchFilterType, test.filterName, test.position, takeExposureType)
			var starts atomic.Int64
			session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences":
					_, _ = io.WriteString(w, `{"items":[],"next_cursor":null,"has_more":false}`)
				case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences/"+sequenceID:
					_, _ = io.WriteString(w, `{"id":"`+sequenceID+`","body":`+body+`}`)
				case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sequences/validate":
					_, _ = io.WriteString(w, `{"valid":true}`)
				case r.Method == http.MethodGet && r.URL.Path == "/api/v1/equipment/camera":
					_, _ = io.WriteString(w, simulatedCameraStatus)
				case r.Method == http.MethodGet && r.URL.Path == "/api/v1/equipment/filterwheel":
					_, _ = io.WriteString(w, test.slots)
				case r.Method == http.MethodGet && r.URL.Path == "/api/v1/profile/filter-wheel/labels":
					_, _ = io.WriteString(w, test.labels)
				case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sequences/"+sequenceID+"/start":
					starts.Add(1)
					w.WriteHeader(http.StatusAccepted)
				default:
					t.Errorf("unexpected Ara request: %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			})
			result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
				Name: "start_sequence", Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"filter-check-01","sequence_id":"` + sequenceID + `"}`),
			})
			if err != nil {
				t.Fatal(err)
			}
			if !result.IsError || starts.Load() != 0 {
				t.Fatalf("start result = %#v, start dispatches = %d; want filter preflight rejection", result, starts.Load())
			}
		})
	}
}

func TestStartSequenceRejectsCameraCapabilityMismatches(t *testing.T) {
	const (
		sequenceID = "7db1118d-57d9-4657-9779-8e1e619b12c4"
		body       = `{"schemaVersion":"openastroara-sequence-v1","$type":"OpenAstroAra.Sequencer.Container.SequentialContainer, OpenAstroAra.Sequencer","Items":{"$values":[{"$type":"NINA.Sequencer.SequenceItem.Imaging.TakeExposure, NINA.Sequencer","ErrorBehavior":2,"ExposureTime":30,"Binning":{"X":1,"Y":1},"Gain":-1,"Offset":-1}]}}`
	)
	tests := []struct {
		name         string
		body         string
		cameraStatus string
	}{
		{name: "exposure above device maximum", body: strings.Replace(body, `"ExposureTime":30`, `"ExposureTime":3601`, 1), cameraStatus: simulatedCameraStatus},
		{name: "binning above device maximum", body: strings.Replace(body, `"X":1`, `"X":5`, 1), cameraStatus: simulatedCameraStatus},
		{name: "gain above device maximum", body: strings.Replace(body, `"Gain":-1`, `"Gain":1`, 1), cameraStatus: simulatedCameraStatus},
		{name: "camera limits unavailable", body: body, cameraStatus: `{"state":"connected","capabilities":{}}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var starts atomic.Int64
			session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences":
					_, _ = io.WriteString(w, `{"items":[],"next_cursor":null,"has_more":false}`)
				case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences/"+sequenceID:
					_, _ = io.WriteString(w, `{"id":"`+sequenceID+`","body":`+test.body+`}`)
				case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sequences/validate":
					_, _ = io.WriteString(w, `{"valid":true}`)
				case r.Method == http.MethodGet && r.URL.Path == "/api/v1/equipment/camera":
					_, _ = io.WriteString(w, test.cameraStatus)
				case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sequences/"+sequenceID+"/start":
					starts.Add(1)
					w.WriteHeader(http.StatusAccepted)
				default:
					t.Errorf("unexpected Ara request: %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			})
			result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
				Name:      "start_sequence",
				Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"camera-cap-check-01","sequence_id":"` + sequenceID + `"}`),
			})
			if err != nil {
				t.Fatal(err)
			}
			if !result.IsError || starts.Load() != 0 {
				t.Fatalf("start result = %#v, start dispatches = %d; want capability preflight rejection", result, starts.Load())
			}
		})
	}
}

func TestStartSequenceRejectsContinueOnErrorBeforeDispatch(t *testing.T) {
	const (
		sequenceID = "7db1118d-57d9-4657-9779-8e1e619b12c4"
		body       = `{"schemaVersion":"openastroara-sequence-v1","$type":"OpenAstroAra.Sequencer.Container.SequentialContainer, OpenAstroAra.Sequencer","Items":{"$values":[{"$type":"NINA.Sequencer.SequenceItem.Imaging.TakeExposure, NINA.Sequencer","ExposureTime":0.1,"ContinueOnError":true}]}}`
	)
	for _, policy := range []string{"legacy", "", `,"ErrorBehavior":0`, `,"ErrorBehavior":"ContinueOnError"`, `,"ErrorBehavior":2,"errorBehavior":0`} {
		t.Run(policy, func(t *testing.T) {
			saved := body
			if policy != "legacy" {
				saved = strings.Replace(strings.Replace(body, takeExposureType, araTakeExposureType, 1), `,"ContinueOnError":true`, policy, 1)
				if validateSupportedSequenceBody(jsontext.Value(saved)) == nil {
					t.Error("allowed unsafe native exposure")
				}
			}
			var starts atomic.Int64
			session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences/"+sequenceID:
					_, _ = io.WriteString(w, `{"id":"`+sequenceID+`","body":`+saved+`}`)
				case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sequences/validate":
					_, _ = io.WriteString(w, `{"valid":true}`)
				case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sequences/"+sequenceID+"/start":
					starts.Add(1)
					w.WriteHeader(http.StatusAccepted)
				default:
					t.Errorf("unexpected Ara request: %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			})
			result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
				Name:      "start_sequence",
				Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"continue-error-01","sequence_id":"` + sequenceID + `"}`),
			})
			if err != nil {
				t.Fatal(err)
			}
			if !result.IsError || starts.Load() != 0 {
				t.Fatalf("start result = %#v, start dispatches = %d; want ContinueOnError preflight rejection", result, starts.Load())
			}
		})
	}
}

func TestValidateCameraExecutionRequirementsUsesCurrentDeviceLimits(t *testing.T) {
	minExposure, maxExposure := 0.001, 3600.0
	minGain, maxGain := 0, 0
	minOffset, maxOffset := 0, 0
	minBin, maxBin := 1, 4
	capabilities := cameraCapabilities{
		MinExposureSec: &minExposure, MaxExposureSec: &maxExposure,
		MinGain: &minGain, MaxGain: &maxGain, MinOffset: &minOffset, MaxOffset: &maxOffset,
		MinBinX: &minBin, MaxBinX: &maxBin, MinBinY: &minBin, MaxBinY: &maxBin,
	}
	defaultValue := -1
	tests := []struct {
		name        string
		requirement sequenceExposureRequirement
		missing     bool
		wantErr     error
	}{
		{name: "valid boundary and defaults", requirement: sequenceExposureRequirement{Exposure: minExposure, Gain: &defaultValue, Offset: &defaultValue, BinX: 1, BinY: 1}},
		{name: "exposure above camera maximum", requirement: sequenceExposureRequirement{Exposure: maxExposure + 1, BinX: 1, BinY: 1}, wantErr: errInvalidArgument},
		{name: "gain above camera maximum", requirement: sequenceExposureRequirement{Exposure: 1, Gain: new(1), BinX: 1, BinY: 1}, wantErr: errInvalidArgument},
		{name: "offset above camera maximum", requirement: sequenceExposureRequirement{Exposure: 1, Offset: new(1), BinX: 1, BinY: 1}, wantErr: errInvalidArgument},
		{name: "binning above camera maximum", requirement: sequenceExposureRequirement{Exposure: 1, BinX: maxBin + 1, BinY: 1}, wantErr: errInvalidArgument},
		{name: "missing device binning limits", requirement: sequenceExposureRequirement{Exposure: 1, BinX: 1, BinY: 1}, missing: true, wantErr: errRunStateUnknown},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			current := capabilities
			if test.missing {
				current.MaxBinY = nil
			}
			err := validateCameraExecutionRequirements(current, []sequenceExposureRequirement{test.requirement})
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("capability check error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestExecutionResultKeepsAcceptanceWhenStateReadIsCanceled(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	client, err := ara.New(ara.Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	instrumentation := toolInstrumentation{
		version: "test", transport: "stdio", logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		observations: &sequenceObservationTracker{seen: make(map[string]struct{}), logger: slog.New(slog.NewTextHandler(io.Discard, nil))},
	}
	result := executionResult(ctx, instrumentation, client, "start", "7db1118d-57d9-4657-9779-8e1e619b12c4", MutationReceipt{
		Outcome: ara.OutcomeAccepted, SequenceID: "7db1118d-57d9-4657-9779-8e1e619b12c4",
	})
	if result.Mutation.Outcome != ara.OutcomeAccepted || result.StateObservationError != "cancelled" || len(result.State) != 0 {
		t.Fatalf("execution result = %+v; want accepted preserved with canceled state observation", result)
	}
}

func TestStartSequenceReturnsUnknownWithoutRetryingAmbiguousResponse(t *testing.T) {
	const (
		sequenceID = "7db1118d-57d9-4657-9779-8e1e619b12c4"
		runID      = "c216e1ba-1929-4c2a-9b14-a8da3777dd42"
		body       = `{"schemaVersion":"openastroara-sequence-v1","$type":"OpenAstroAra.Sequencer.Container.SequentialContainer, OpenAstroAra.Sequencer","Items":{"$values":[{"$type":"NINA.Sequencer.SequenceItem.Imaging.TakeExposure, NINA.Sequencer","ErrorBehavior":2,"ExposureTime":30}]}}`
	)
	var starts atomic.Int64
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences":
			_, _ = io.WriteString(w, `{"items":[],"next_cursor":null,"has_more":false}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences/"+sequenceID:
			_, _ = io.WriteString(w, `{"id":"`+sequenceID+`","body":`+body+`}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sequences/validate":
			_, _ = io.WriteString(w, `{"valid":true}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/equipment/camera":
			_, _ = io.WriteString(w, simulatedCameraStatus)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sequences/"+sequenceID+"/start":
			starts.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"title":"response lost after dispatch"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sequences/"+sequenceID+"/state":
			_, _ = io.WriteString(w, `{"sequence_id":"`+sequenceID+`","run_id":"`+runID+`","state":"running"}`)
		default:
			t.Errorf("unexpected Ara request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	arguments := json.RawMessage(`{"control_id":"control-01","intent_id":"uncertain-start-01","sequence_id":"` + sequenceID + `"}`)
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "start_sequence", Arguments: arguments})
	if err != nil || result.IsError {
		t.Fatalf("uncertain start result = %#v, error = %v; want structured unknown outcome", result, err)
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(encoded, []byte(`"outcome":"unknown"`)) || !bytes.Contains(encoded, []byte(`"error_class":"upstream_error"`)) ||
		!bytes.Contains(encoded, []byte(`"retry_safe":false`)) || !bytes.Contains(encoded, []byte(`"sequence_id":"`+sequenceID+`"`)) ||
		!bytes.Contains(encoded, []byte(`"state":"running"`)) || starts.Load() != 1 {
		t.Fatalf("uncertain start result = %s, Ara starts = %d", encoded, starts.Load())
	}
	replayed, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "start_sequence", Arguments: arguments})
	if err != nil || replayed.IsError {
		t.Fatalf("uncertain start replay = %#v, error = %v", replayed, err)
	}
	if starts.Load() != 1 {
		t.Fatalf("uncertain start replay dispatched again; requests = %d", starts.Load())
	}
}

func TestFramePause(t *testing.T) {
	const id = "7db1118d-57d9-4657-9779-8e1e619b12c4"
	const run = "c216e1ba-1929-4c2a-9b14-a8da3777dd42"
	for _, sha := range []string{"unknown", "ec9c78a18c88629bcdbca36e9345b2766b322574"} {
		var calls atomic.Int64
		session, _ := sequenceSessionAt(t, sha, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v1/sequences/" + id + "/state":
				io.WriteString(w, `{"sequence_id":"`+id+`","run_id":"`+run+`","state":"running"}`)
			case "/api/v1/sequences/" + id + "/pause":
				calls.Add(1)
				b, _ := io.ReadAll(r.Body)
				if string(b) != `{"after_frame":true}` {
					t.Errorf("pause body %s", b)
				}
				w.WriteHeader(202)
			default:
				t.Errorf("unexpected %s", r.URL.Path)
			}
		})
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "pause_sequence", Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"frame-01","sequence_id":"` + id + `","expected_run_id":"` + run + `","after_frame":true}`)})
		if err != nil || result.IsError != (sha == "unknown") || (calls.Load() == 1) != (sha != "unknown") {
			t.Fatalf("build %s, calls %d, result %+v, error %v", sha, calls.Load(), result, err)
		}
	}
}

func TestDeferredStop(t *testing.T) {
	testRunCommand(t, "stop_sequence_after_frame", "stop-after-frame")
}

func testRunCommand(t *testing.T, tool, route string) {
	t.Helper()
	const id = "7db1118d-57d9-4657-9779-8e1e619b12c4"
	const run = "c216e1ba-1929-4c2a-9b14-a8da3777dd42"
	var calls atomic.Int64
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/sequences/" + id + "/state":
			io.WriteString(w, `{"sequence_id":"`+id+`","run_id":"`+run+`","state":"running"}`)
		case "POST /api/v1/sequences/" + id + "/" + route:
			calls.Add(1)
			w.WriteHeader(202)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: json.RawMessage(`{"control_id":"control-01","intent_id":"command-01","sequence_id":"` + id + `","expected_run_id":"` + run + `"}`)})
	if err != nil || result.IsError || calls.Load() != 1 {
		t.Fatalf("calls %d, result %+v, error %v", calls.Load(), result, err)
	}
}

func TestSequencePlan(t *testing.T) {
	const id = "7db1118d-57d9-4657-9779-8e1e619b12c4"
	session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/v1/sequences/"+id+"/plan" {
			t.Errorf("unexpected %s", r.URL.Path)
		}
		io.WriteString(w, `{"sequence_id":"`+id+`","run_id":null,"targets":[{"name":"Flats","calibration":true,"rows":[{"frames_done":2,"frames_total":5}]}]}`)
	})
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_sequence_plan", Arguments: SequenceInput{SequenceID: id}})
	if err != nil || result.IsError {
		t.Fatalf("plan %v, %v", result, err)
	}
	b, _ := json.Marshal(result.StructuredContent)
	if !bytes.Contains(b, []byte(`"frames_done":2`)) || !bytes.Contains(b, []byte(`"run_id":null`)) {
		t.Fatalf("plan %s", b)
	}
}
func TestSkipTarget(t *testing.T) { testRunCommand(t, "skip_sequence_target", "skip-target") }

func TestEditFields(t *testing.T) {
	const id = "7db1118d-57d9-4657-9779-8e1e619b12c4"
	const run = "c216e1ba-1929-4c2a-9b14-a8da3777dd42"
	const valid = `{"id":"` + id + `","name":"edited","body":{"schemaVersion":"openastroara-sequence-v1","$type":"OpenAstroAra.Sequencer.Container.SequentialContainer, OpenAstroAra.Sequencer","Items":{"$values":[{"$type":"OpenAstroAra.Sequencer.SequenceItem.Imaging.TakeExposure, OpenAstroAra.Sequencer","ExposureTime":20,"ImageType":"LIGHT","ErrorBehavior":2}]}},"modified_utc":"2026-12-01T01:01:00Z"}`
	for _, tc := range []struct {
		status int
		body   string
		want   string
	}{
		{200, valid, "edited"},
		{200, strings.Replace(valid, `"ExposureTime":20`, `"ExposureTime":40`, 1), "unknown"},
		{200, strings.Replace(valid, `"$values":[`, `"$values":[{},`, 1), "unknown"},
		{200, `{"id":"` + id + `","body":{"schemaVersion":"openastroara-sequence-v1","$type":"Container"},"modified_utc":"2026-12-01T01:01:00Z"}`, "unknown"},
		{200, `{"id":"` + id + `","body":{},"modified_utc":"2026-12-01T01:01:00Z"}`, "unknown"},
		{200, `{"id":"` + id + `","body":{"Items":[]}}`, "unknown"},
		{200, `{"id":"` + id + `","modified_utc":"2026-12-01T01:01:00Z"}`, "unknown"},
		{409, "", ""}, {422, "", ""}, {500, "", "unknown"},
	} {
		status := tc.status
		var calls atomic.Int64
		session, _ := sequenceSessionAt(t, "ec9c78a18c88629bcdbca36e9345b2766b322574", func(w http.ResponseWriter, r *http.Request) {
			switch r.Method + " " + r.URL.Path {
			case "GET /api/v1/sequences/" + id + "/state":
				io.WriteString(w, `{"sequence_id":"`+id+`","run_id":"`+run+`","state":"paused"}`)
			case "GET /api/v1/equipment/camera":
				io.WriteString(w, simulatedCameraStatus)
			case "POST /api/v1/sequences/" + id + "/pause":
				w.WriteHeader(http.StatusAccepted)
			case "POST /api/v1/sequences/" + id + "/run/fields":
				calls.Add(1)
				b, _ := io.ReadAll(r.Body)
				if !bytes.Contains(b, []byte(`"base_modified_utc":"2026-12-01T01:00:00Z"`)) || !bytes.Contains(b, []byte(`"value":20`)) || bytes.Contains(b, []byte("control_id")) {
					t.Errorf("edit body %s", b)
				}
				w.WriteHeader(status)
				if status == 200 {
					io.WriteString(w, tc.body)
				}
			default:
				t.Errorf("unexpected %s", r.URL.Path)
			}
		})
		paused, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "pause_sequence", Arguments: map[string]string{"control_id": "control-01", "intent_id": "hold-01", "sequence_id": id, "expected_run_id": run}})
		if err != nil || paused.IsError {
			t.Fatalf("pause %v %v", paused, err)
		}
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "update_sequence_run_fields", Arguments: json.RawMessage(`{"control_id":"control-01","confirm_rewrite":true,"intent_id":"fields-01","sequence_id":"` + id + `","expected_run_id":"` + run + `","base_modified_utc":"2026-12-01T01:00:00Z","changes":[{"target":"item","path":[0],"key":"ExposureTime","value":20},{"target":"item","path":[0],"key":"ImageType","value":"LIGHT"}]}`)})
		if err != nil || result.IsError != (status == 409 || status == 422) || calls.Load() != 1 {
			t.Fatalf("status %d calls %d, result %+v, error %v", status, calls.Load(), result, err)
		}
		b, _ := json.Marshal(result.StructuredContent)
		if tc.want == "edited" {
			var out struct {
				Sequence struct {
					Body json.RawMessage `json:"body"`
				} `json:"sequence"`
			}
			if err := json.Unmarshal(b, &out); err != nil {
				t.Fatal(err)
			}
			if err := validateSupportedSequenceBody(jsontext.Value(out.Sequence.Body)); err != nil {
				t.Fatalf("cannot restart edited body: %v", err)
			}
			requirements, err := sequenceRequirements(jsontext.Value(out.Sequence.Body))
			if err != nil || len(requirements.Exposures) != 1 || requirements.Exposures[0].Exposure != 20 {
				t.Fatalf("edited requirements: %+v %v", requirements, err)
			}
		}
		if !bytes.Contains(b, []byte(tc.want)) {
			t.Fatalf("result %s", b)
		}
	}
}

func TestResumeAcceptedStillHeld(t *testing.T) {
	const id = "7db1118d-57d9-4657-9779-8e1e619b12c4"
	const run = "c216e1ba-1929-4c2a-9b14-a8da3777dd42"
	for _, tc := range []struct{ state, before, after, description string }{
		{"paused", `"tracking_lost"`, "null", "Conditions are unsafe, so the mount stays parked. Press Resume when it is safe"},
		{"pausedawaitinguser", `"meridian_refused"`, `"meridian_refused"`, "The mount is not tracking after the failed meridian flip. Check it and point it at your target, then press Resume"},
	} {
		t.Run(tc.state, func(t *testing.T) {
			var posted atomic.Bool
			session, _ := newSequenceAuthoringTestSession(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /api/v1/sequences/" + id + "/state":
					reason, description := tc.before, "Paused"
					if posted.Load() {
						reason, description = tc.after, tc.description
					}
					fmt.Fprintf(w, `{"sequence_id":%q,"run_id":%q,"state":%q,"reason_code":%s,"current_instruction_description":%q}`, id, run, tc.state, reason, description)
				case "POST /api/v1/sequences/" + id + "/resume":
					if posted.Swap(true) {
						t.Error("repeated resume")
					}
					w.WriteHeader(http.StatusAccepted)
				default:
					t.Errorf("unexpected %s", r.URL)
				}
			})
			result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "resume_sequence", Arguments: map[string]string{"control_id": "control-01", "intent_id": "resume-01", "sequence_id": id, "expected_run_id": run}})
			if err != nil || result.IsError {
				t.Fatalf("resume %v, %v", result, err)
			}
			var got struct {
				Mutation MutationReceipt `json:"mutation"`
				State    struct {
					RunID       string          `json:"run_id"`
					State       string          `json:"state"`
					Reason      json.RawMessage `json:"reason_code"`
					Description string          `json:"current_instruction_description"`
				} `json:"state"`
			}
			b, err := json.Marshal(result.StructuredContent)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(b, &got); err != nil {
				t.Fatal(err)
			}
			if !posted.Load() || got.Mutation.Outcome != ara.OutcomeAccepted || got.State.RunID != run || got.State.State != tc.state || string(got.State.Reason) != tc.after || got.State.Description != tc.description {
				t.Fatalf("resume observation %s", b)
			}
		})
	}
}

func TestUnsafeRunEdit(t *testing.T) {
	const id = "7db1118d-57d9-4657-9779-8e1e619b12c4"
	const run = "c216e1ba-1929-4c2a-9b14-a8da3777dd42"
	for key, value := range map[string]any{"DeferredPause": 20, "DaemonPause": 20, "RunningSingle": 20, "RunningBatch": 20, "NoConsent": 20, "MaxExposure": 120, "FrameCount": 0, "ImageType": "light", "Filter": map[string]any{"_position": 0, "_name": "Ha"}, "Attempts": 3, "Iterations": 1000000, "MinExposureSec": 0, "MaxExposureSec": 600, "Name": "rename", "ErrorBehavior": "ContinueOnError", "ContinueOnError": true, "ExposureTime": 600, "Gain": 5, "Offset": 8, "Binning": map[string]int{"X": 1, "Y": 1, "x": 5}} {
		t.Run(key, func(t *testing.T) {
			sha := "ec9c78a18c88629bcdbca36e9345b2766b322574"
			consent := key != "NoConsent"
			if !consent {
				key = "ExposureTime"
			}
			if key == "Name" {
				key, value = "ExposureTime", 20
				sha = "unverified"
			}
			changes := []map[string]any{{"path": []int{0}, "target": "item", "key": key, "value": value}}
			state := "paused"
			if key == "DeferredPause" {
				state = "running"
				changes[0]["key"] = "ExposureTime"
			}
			if key == "DaemonPause" {
				changes[0]["key"] = "ExposureTime"
			}
			if key == "RunningBatch" || key == "RunningSingle" {
				state = "running"
				changes[0]["key"] = "ExposureTime"
			}
			if key == "RunningBatch" {
				changes[0]["key"] = "ExposureTime"
				changes = append(changes, map[string]any{"path": []int{1}, "target": "item", "key": "ImageType", "value": "LIGHT"})
			}
			session, _ := sequenceSessionAt(t, sha, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /api/v1/sequences/" + id + "/state":
					io.WriteString(w, `{"sequence_id":"`+id+`","run_id":"`+run+`","state":"`+state+`"}`)
				case "POST /api/v1/sequences/" + id + "/pause":
					state = "paused"
					w.WriteHeader(202)
				case "GET /api/v1/equipment/camera":
					io.WriteString(w, strings.Replace(simulatedCameraStatus, "3600", "60", 1))
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL)
				}
			})
			if key != "DaemonPause" && key != "RunningBatch" && key != "RunningSingle" {
				res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "pause_sequence", Arguments: map[string]any{"control_id": "control-01", "intent_id": "wait-01", "sequence_id": id, "expected_run_id": run, "after_frame": key == "DeferredPause"}})
				if err != nil || res.IsError {
					t.Fatalf("pause %v %v", res, err)
				}
			}
			res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "update_sequence_run_fields", Arguments: map[string]any{
				"sequence_id": id, "expected_run_id": run, "control_id": "control-01", "intent_id": "fields-01", "confirm_rewrite": consent, "base_modified_utc": "2026-12-01T01:00:00Z",
				"changes": changes,
			}})
			if err != nil || !res.IsError {
				t.Fatalf("edit error %v, %v", res, err)
			}
		})
	}
}

func TestRejectDarkFlatShutter(t *testing.T) {
	if err := validateTakeExposure(map[string]jsontext.Value{"ExposureTime": jsontext.Value("1"), "ImageType": jsontext.Value(`"DARKFLAT"`)}); err != nil {
		t.Fatal(err)
	}
	if validSequenceImageType(jsontext.Value(`"DARKFLAT"`)) {
		t.Fatal("Ara opens the shutter for DARKFLAT")
	}
}

func TestSavedExposureFieldCase(t *testing.T) {
	for _, extra := range []string{`"imageType":"DARKFLAT"`, `"exposureTime":9000`, `"Binning":{"X":1,"Y":1,"x":0}`} {
		body := jsontext.Value(`{"schemaVersion":"openastroara-sequence-v1","$type":"` + sequentialContainerType + `","Items":{"$values":[{"$type":"` + araTakeExposureType + `","ExposureTime":20,"ErrorBehavior":2,` + extra + `}]}}`)
		if validateSupportedSequenceBody(body) == nil {
			t.Errorf("accepted %s", extra)
		}
	}
}

func TestExposurePolicyRoundTrip(t *testing.T) {
	for _, typ := range []string{takeExposureType, araTakeExposureType} {
		for policy, want := range map[string]bool{"": false, `,"ErrorBehavior":0`: false, `,"ErrorBehavior":2`: true} {
			body := jsontext.Value(`{"schemaVersion":"openastroara-sequence-v1","$type":"` + sequentialContainerType + `","Items":{"$values":[{"$type":"` + typ + `","ExposureTime":20` + policy + `}]}}`)
			if err := validateSupportedSequenceBody(body); (err == nil) != want {
				t.Errorf("%s policy %s: %v", typ, policy, err)
			}
		}
	}
}

func TestSavedFilterReference(t *testing.T) {
	body := jsontext.Value(`{"schemaVersion":"openastroara-sequence-v1","$type":"` + sequentialContainerType + `","Items":{"$values":[{"$type":"` + switchFilterType + `","Filter":{"$id":"4","_name":"L","_position":1}},{"$type":"` + switchFilterType + `","Filter":{"$ref":"4"}},{"$type":"` + araTakeExposureType + `","ErrorBehavior":2,"ExposureTime":1}]}}`)
	if err := validateSupportedSequenceBody(body); err != nil {
		t.Fatal(err)
	}
	req, err := sequenceRequirements(body)
	if err != nil || len(req.Filters) != 2 || req.Filters[1].Name != "L" || req.Filters[1].Position != 1 {
		t.Fatal(req, err)
	}
	for _, bad := range []string{`"$ref":"5"`, `"$ref":"4","_position":0`, `"$id":"4","_name":"R","_position":2`} {
		if validateSupportedSequenceBody(jsontext.Value(strings.Replace(string(body), `"$ref":"4"`, bad, 1))) == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestSavedContainerAliases(t *testing.T) {
	for _, extra := range []string{`"items":[{"$type":"` + araTakeExposureType + `","ErrorBehavior":0,"ExposureTime":600}]`, `"conditions":[]`, `"triggers":[]`, `"Conditions":[{"$type":"` + loopConditionType + `","Iterations":1,"iterations":9000}]`} {
		body := jsontext.Value(`{"schemaVersion":"openastroara-sequence-v1","$type":"` + sequentialContainerType + `","Items":{"$values":[{"$type":"` + araTakeExposureType + `","ExposureTime":1,"ErrorBehavior":2}]},` + extra + `}`)
		if validateSupportedSequenceBody(body) == nil {
			t.Errorf("accepted %s", extra)
		}
	}
}
