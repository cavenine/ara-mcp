// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ara

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strconv"
	"uuid"
)

// A dispatch with an unexpected success reply may already have changed equipment.
func (c *Client) rigPost(ctx context.Context, route, requestID string, body jsontext.Value, status int) (jsontext.Value, Result, error) {
	var data jsontext.Value
	result, err := c.do(ctx, request{Method: http.MethodPost, Route: route, Body: body, RequestID: requestID}, &data)
	if err != nil {
		return nil, result, err
	}
	if result.Status != status || (status == 200 || len(data) > 0) && data.Kind() != '{' {
		result.Outcome = OutcomeUnknown
		return nil, result, errors.New("unexpected Ara equipment response")
	}
	return data, result, nil
}

// VerifyMount requests a solve without sending a mount motion or sync.
func (c *Client) VerifyMount(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	body, result, err := c.rigPost(ctx, "/equipment/telescope/verify-position-by-solve", requestID, nil, 200)
	if err != nil {
		return nil, result, err
	}
	var solve struct {
		Outcome string `json:"outcome"`
	}
	if json.Unmarshal(body, &solve) != nil || !refusalToken.MatchString(solve.Outcome) {
		result.Outcome = OutcomeUnknown
		return nil, result, &RequestError{Class: "decode", Outcome: OutcomeUnknown, cause: errors.New("invalid solve verdict")}
	}
	result.SolveOutcome = solve.Outcome
	return body, result, nil
}

// HaltFocuser dispatches one Ara request without retry.
func (c *Client) HaltFocuser(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/focuser/halt", requestID, nil, 202)
}

// HaltRotator dispatches one Ara request without retry.
func (c *Client) HaltRotator(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/rotator/halt", requestID, nil, 202)
}

// CancelEndNight dispatches one Ara request without retry.
func (c *Client) CancelEndNight(ctx context.Context, expected, requestID string) (jsontext.Value, Result, error) {
	body, result, err := c.rigPost(ctx, "/end-night/cancel", requestID, nil, 200)
	if err != nil {
		return nil, result, err
	}
	var status struct {
		ID        string `json:"run_id"`
		State     string `json:"state"`
		Requested *bool  `json:"cancel_requested"`
	}
	if json.Unmarshal(body, &status) == nil && status.ID == expected && status.Requested != nil {
		result.ReceiptID = expected
		switch {
		case status.State == "cancelled":
			result.Outcome = OutcomeCompleted
		case !*status.Requested:
			result.Outcome = OutcomeFailed
			return nil, result, errors.New("Ara did not accept End Night cancellation")
		case status.State == "running":
			result.Outcome = OutcomeAccepted
		default:
			result.Outcome = OutcomeUnknown
		}
		return body, result, nil
	}
	result.Outcome = OutcomeUnknown
	return nil, result, &RequestError{Class: "decode", Outcome: OutcomeUnknown, cause: errors.New("invalid End Night cancellation receipt")}
}

// EndNight disables both host actions explicitly. A bare POST powers off the host.
func (c *Client) EndNight(ctx context.Context, mount, requestID string) (jsontext.Value, Result, error) {
	if mount != "leave" && mount != "home" && mount != "park" {
		return nil, Result{Outcome: OutcomeFailed}, errors.New("invalid mount choice")
	}
	body, result, err := c.rigPost(ctx, "/end-night", requestID, []byte(`{"shut_down_host":false,"mount":"`+mount+`","restart_host":false}`), 202)
	if err != nil {
		return nil, result, err
	}
	var run struct {
		ID uuid.UUID `json:"run_id"`
	}
	if json.Unmarshal(body, &run) != nil || run.ID == uuid.Nil() {
		result.Outcome = OutcomeUnknown
		result.ReceiptID = ""
		return nil, result, errors.New("invalid Ara end-night run ID")
	}
	result.ReceiptID = run.ID.String()
	return body, result, nil
}

func (c *Client) rigJSON[T any](ctx context.Context, route, requestID string, requestBody T, status int) (jsontext.Value, Result, error) {
	b, err := json.Marshal(requestBody)
	if err != nil {
		return nil, Result{Outcome: OutcomeFailed}, err
	}
	return c.rigPost(ctx, route, requestID, b, status)
}

// InstalledFilter reports an operator-confirmed position to a manual wheel.
func (c *Client) InstalledFilter(ctx context.Context, position int32, id string) (jsontext.Value, Result, error) {
	return c.rigJSON(ctx, "/equipment/filterwheel/installed", id, struct {
		Position int32 `json:"position"`
	}{position}, 204)
}

// CancelFilterSwap dispatches one Ara request without retry.
func (c *Client) CancelFilterSwap(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/filterwheel/swap/cancel", requestID, nil, 204)
}

// TrackingRate asks Ara to select an advertised drive rate.
func (c *Client) TrackingRate(ctx context.Context, rate, id string) (jsontext.Value, Result, error) {
	return c.rigJSON(ctx, "/equipment/telescope/trackingrate", id, struct {
		Rate string `json:"rate"`
	}{rate}, 202)
}

// DomeFollow changes Ara's slit following mode.
func (c *Client) DomeFollow(ctx context.Context, enabled bool, id string) (jsontext.Value, Result, error) {
	return c.rigJSON(ctx, "/equipment/dome/follow", id, struct {
		Enabled bool `json:"enabled"`
	}{enabled}, 200)
}

// StopBahtinov dispatches one Ara request without retry.
func (c *Client) StopBahtinov(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/bahtinov-focus/stop", requestID, nil, 204)
}

// CancelOffsets dispatches one Ara request without retry.
func (c *Client) CancelOffsets(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/filterwheel/offsets/calibration/cancel", requestID, nil, 204)
}

// SaveOffsets dispatches one Ara request without retry.
func (c *Client) SaveOffsets(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/filterwheel/offsets/calibration/save", requestID, nil, 204)
}

// DiscardOffsets dispatches one Ara request without retry.
func (c *Client) DiscardOffsets(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/filterwheel/offsets/calibration/discard", requestID, nil, 204)
}

// StartLiveViewStack dispatches one Ara request without retry.
func (c *Client) StartLiveViewStack(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/camera/liveview/stack/start", requestID, nil, 202)
}

// ResetLiveViewStack dispatches one Ara request without retry.
func (c *Client) ResetLiveViewStack(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/camera/liveview/stack/reset", requestID, nil, 204)
}

// StopLiveViewStack dispatches one Ara request without retry.
func (c *Client) StopLiveViewStack(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/camera/liveview/stack/stop", requestID, nil, 204)
}

// StartSessionStack dispatches one Ara request without retry.
func (c *Client) StartSessionStack(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/camera/live-stack/start", requestID, nil, 202)
}

// ResetSessionStack dispatches one Ara request without retry.
func (c *Client) ResetSessionStack(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/camera/live-stack/reset", requestID, nil, 204)
}

// StopSessionStack dispatches one Ara request without retry.
func (c *Client) StopSessionStack(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/camera/live-stack/stop", requestID, nil, 204)
}

// MaskSettings configure Bahtinov focus captures.
type MaskSettings struct {
	Exposure float64 `json:"exposure_sec" jsonschema:"Exposure in seconds between 0.05 and 30"`
	Binning  int32   `json:"binning" jsonschema:"Camera binning from 1 to 4"`
}

// StartMaskFocus starts a Bahtinov capture loop.
func (c *Client) StartMaskFocus(ctx context.Context, i MaskSettings, id string) (jsontext.Value, Result, error) {
	return c.rigJSON(ctx, "/bahtinov-focus/start", id, i, 202)
}

// MaskPixel is a position on the full binned frame, before preview cropping.
type MaskPixel struct {
	X int32 `json:"x"`
	Y int32 `json:"y"`
}

// PickMaskStar locks the focus readout to the selected star.
func (c *Client) PickMaskStar(ctx context.Context, i MaskPixel, id string) (jsontext.Value, Result, error) {
	return c.rigJSON(ctx, "/bahtinov-focus/pick", id, i, 204)
}

// OffsetSelection identifies the slots for a filter focus calibration.
type OffsetSelection struct {
	Positions []int32 `json:"positions" jsonschema:"Selected filter slot indices including at least one non-reference filter"`
}

// StartOffsets returns the calibration job without saving its results.
func (c *Client) StartOffsets(ctx context.Context, i OffsetSelection, id string) (jsontext.Value, Result, error) {
	body, result, err := c.rigJSON(ctx, "/equipment/filterwheel/offsets/calibrate", id, i, http.StatusAccepted)
	if err != nil {
		return nil, result, err
	}
	var job struct {
		ID uuid.UUID `json:"job_id"`
	}
	if json.Unmarshal(body, &job) != nil || job.ID == uuid.Nil() {
		result.Outcome = OutcomeUnknown
		result.ReceiptID = ""
		return nil, result, errors.New("invalid Ara filter calibration job ID")
	}
	result.ReceiptID = job.ID.String()
	return body, result, nil
}

// PreviewSource selects an Ara-rendered JPEG.
type PreviewSource uint8

const (
	MaskPreview PreviewSource = iota
	SessionPreview
	LiveViewPreview
)

// RigPreview reads at most one bounded frame. HTTP 204 means no frame yet.
func (c *Client) RigPreview(ctx context.Context, source PreviewSource, id string) ([]byte, *int64, error) {
	var route string
	switch source {
	case MaskPreview:
		route = "/bahtinov-focus/frame"
	case SessionPreview:
		route = "/equipment/camera/live-stack/frame"
	case LiveViewPreview:
		route = "/equipment/camera/liveview/stack/frame"
	default:
		return nil, nil, errors.New("invalid Ara preview source")
	}
	var b []byte
	var seq string
	result, err := c.do(ctx, request{Method: http.MethodGet, Route: route, RequestID: id, RawResponse: true, MaxResponseBytes: maxPreviewBytes, ResponseHeader: "X-Frame-Seq", ResponseHeaderValue: &seq}, &b)
	if err != nil || result.Status == 204 {
		return nil, nil, err
	}
	if result.Status != 200 || len(b) < 4 || b[0] != 255 || b[1] != 216 || b[len(b)-2] != 255 || b[len(b)-1] != 217 {
		return nil, nil, errors.New("invalid Ara preview")
	}
	if source == MaskPreview {
		n, err := strconv.ParseInt(seq, 10, 64)
		if err != nil || n < 0 {
			return nil, nil, &RequestError{Class: "decode", Outcome: OutcomeFailed, cause: errors.New("invalid mask frame sequence")}
		}
		return b, &n, nil
	}
	return b, nil, nil
}

// CheckEndNightReady verifies mount choice support and rules out active shutdown.
func (c *Client) CheckEndNightReady(ctx context.Context, requestID string) error {
	data, _, err := c.EndNightStatus(ctx, requestID)
	if err != nil {
		return err
	}
	var status struct {
		State       string   `json:"state"`
		HostActions []string `json:"host_actions"`
	}
	if json.Unmarshal(data, &status) != nil || status.HostActions == nil {
		return errors.New("Ara does not advertise mount choice support")
	}
	switch status.State {
	case "idle", "complete", "cancelled", "stopped":
		return nil
	default:
		return errors.New("End Night active or state unknown")
	}
}

// StopCorrection dispatches one Ara request without retry.
func (c *Client) StopCorrection(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/polaralign/correction/stop", requestID, nil, 202)
}

// ResumeCorrection dispatches one Ara request without retry.
func (c *Client) ResumeCorrection(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/polaralign/correction/resume", requestID, nil, 202)
}

// HomeAligner dispatches one Ara request without retry.
func (c *Client) HomeAligner(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/polaraligner/home", requestID, nil, 202)
}

// StopAligner dispatches one Ara request without retry.
func (c *Client) StopAligner(ctx context.Context, requestID string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/equipment/polaraligner/stop", requestID, nil, 202)
}

// CheckEndNightRun binds Ara's untargeted cancellation to the observed run.
func (c *Client) CheckEndNightRun(ctx context.Context, expected, requestID string) error {
	data, _, err := c.EndNightStatus(ctx, requestID)
	if err != nil {
		return err
	}
	var status struct {
		ID    uuid.UUID `json:"run_id"`
		State string    `json:"state"`
	}
	if json.Unmarshal(data, &status) != nil || status.State != "running" || status.ID == uuid.Nil() || status.ID.String() != expected {
		return errors.New("End Night run is no longer active or does not match")
	}
	return nil
}
