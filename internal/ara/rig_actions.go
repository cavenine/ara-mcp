// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ara

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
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
