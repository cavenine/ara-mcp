// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ara

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
)

const araWebSocketVersion = "1"

// WebSocketEvent is a bounded context projection of Ara's event stream.
type WebSocketEvent struct {
	Probe      *TrackingProbe     `json:"tracking_probe,omitzero"`
	Section    string             `json:"section,omitempty"`
	Alignment  *AlignmentProgress `json:"alignment,omitzero"`
	Swap       *ManualSwap        `json:"manual_swap,omitzero"`
	Night      *NightProgress     `json:"end_night,omitzero"`
	MountLimit *MountLimit        `json:"mount_limit,omitzero"`
	RunProgress
	Type                    string                 `json:"type"`
	Timestamp               string                 `json:"ts,omitempty"`
	Seq                     int64                  `json:"seq"`
	Gap                     bool                   `json:"gap,omitzero"`
	SequenceID              string                 `json:"sequence_id,omitempty"`
	RunID                   string                 `json:"run_id,omitempty"`
	JobID                   string                 `json:"job_id,omitempty"`
	FrameID                 string                 `json:"frame_id,omitempty"`
	DeviceType              string                 `json:"device_type,omitempty"`
	DeviceID                string                 `json:"device_id,omitempty"`
	DeviceName              string                 `json:"device_name,omitempty"`
	Kind                    string                 `json:"kind,omitempty"`
	Details                 string                 `json:"details,omitempty"`
	Action                  string                 `json:"action,omitempty"`
	DetectedUTC             string                 `json:"detected_utc,omitempty"`
	Removed                 bool                   `json:"removed,omitzero"`
	State                   string                 `json:"state,omitempty"`
	InstructionsCompleted   int                    `json:"instructions_completed"`
	InstructionsTotal       int                    `json:"instructions_total"`
	CurrentInstructionIndex *int                   `json:"current_instruction_index,omitempty"`
	FailedInstructionIndex  *int                   `json:"failed_instruction_index,omitempty"`
	FailedInstructionName   string                 `json:"failed_instruction_name,omitempty"`
	FailureReason           string                 `json:"failure_reason,omitempty"`
	Exposure                *ExposureEventContext  `json:"exposure,omitempty"`
	Guider                  *GuiderEventContext    `json:"guider,omitempty"`
	Autofocus               *AutofocusEventContext `json:"autofocus,omitempty"`
}

// ExposureEventContext is the bounded payload subset for camera exposure lifecycle events.
type ExposureEventContext struct {
	FrameID     string   `json:"frame_id,omitempty"`
	ExposureSec *float64 `json:"exposure_sec,omitempty"`
	StartedUTC  string   `json:"started_utc,omitempty"`
	Kind        string   `json:"kind,omitempty"`
	FilterName  string   `json:"filter_name,omitempty"`
	ElapsedMS   *int64   `json:"elapsed_ms,omitempty"`
	Reason      string   `json:"reason,omitempty"`
}

// GuiderEventContext retains bounded guide-step measurements and session markers.
type GuiderEventContext struct {
	OperationID      string   `json:"operation_id,omitempty"`
	Operation        string   `json:"operation,omitempty"`
	OK               *bool    `json:"ok,omitzero"`
	Kind             string   `json:"kind,omitempty"`
	Frame            *int     `json:"frame,omitempty"`
	TimeSec          *float64 `json:"time_sec,omitempty"`
	RARawPX          *float64 `json:"ra_raw_px,omitempty"`
	DecRawPX         *float64 `json:"dec_raw_px,omitempty"`
	RAArcsec         *float64 `json:"ra_arcsec,omitempty"`
	DecArcsec        *float64 `json:"dec_arcsec,omitempty"`
	RADurationMS     *float64 `json:"ra_duration_ms,omitempty"`
	DecDurationMS    *float64 `json:"dec_duration_ms,omitempty"`
	PixelScaleArcsec *float64 `json:"pixel_scale_arcsec,omitempty"`
	StarMass         *float64 `json:"star_mass,omitempty"`
	SNR              *float64 `json:"snr,omitempty"`
	DXPX             *float64 `json:"dx_px,omitempty"`
	DYPX             *float64 `json:"dy_px,omitempty"`
	DistancePX       *float64 `json:"distance_px,omitempty"`
	SettleTimeSec    *float64 `json:"settle_time_sec,omitempty"`
	Status           *int     `json:"status,omitempty"`
	Error            string   `json:"error,omitempty"`
}

// AutofocusEventContext retains bounded probe, fit, and run lifecycle details.
type AutofocusEventContext struct {
	Mode             string   `json:"mode,omitempty"`
	Phase            string   `json:"phase,omitempty"`
	Algorithm        string   `json:"algorithm,omitempty"`
	Reason           string   `json:"reason,omitempty"`
	Severity         string   `json:"severity,omitempty"`
	StepIndex        *int     `json:"step_index,omitempty"`
	ShotIndex        *int     `json:"shot_index,omitempty"`
	Position         *int     `json:"position,omitempty"`
	Stars            *int     `json:"stars,omitempty"`
	StarsUsed        *int     `json:"stars_used,omitempty"`
	TotalSteps       *int     `json:"total_steps,omitempty"`
	FinalPosition    *int     `json:"final_position,omitempty"`
	FinalStars       *int     `json:"final_stars,omitempty"`
	Probes           *int     `json:"probes,omitempty"`
	RestoredPosition *int     `json:"restored_position,omitempty"`
	Kept             *bool    `json:"kept,omitempty"`
	Usable           *bool    `json:"usable,omitempty"`
	WithinRange      *bool    `json:"within_range,omitempty"`
	HFR              *float64 `json:"hfr,omitempty"`
	RSquared         *float64 `json:"r_squared,omitempty"`
	BestPosition     *float64 `json:"best_position,omitempty"`
	PredictedHFR     *float64 `json:"predicted_hfr,omitempty"`
	FinalHFR         *float64 `json:"final_hfr,omitempty"`
	DurationSeconds  *float64 `json:"duration_seconds,omitempty"`
	OffsetPercent    *float64 `json:"offset_percent,omitempty"`
	DirectionDegrees *float64 `json:"direction_degrees,omitempty"`
}

type websocketEventPayload struct {
	SequenceID              string `json:"sequence_id"`
	RunID                   string `json:"run_id"`
	JobID                   string `json:"job_id"`
	FrameID                 string `json:"frame_id"`
	DeviceType              string `json:"device_type"`
	DeviceID                string `json:"device_id"`
	DeviceName              string `json:"device_name"`
	Kind                    string `json:"kind"`
	Details                 string `json:"details"`
	Action                  string `json:"action"`
	DetectedUTC             string `json:"detected_utc"`
	Removed                 bool   `json:"removed"`
	State                   string `json:"state"`
	InstructionsCompleted   int    `json:"instructions_completed"`
	InstructionsTotal       int    `json:"instructions_total"`
	CurrentInstructionIndex *int   `json:"current_instruction_index"`
	FailedInstructionIndex  *int   `json:"failed_instruction_index"`
	FailedInstructionName   string `json:"failed_instruction_name"`
	FailureReason           string `json:"failure_reason"`
}

// WebSocketHandshakeError contains only the HTTP status, never the server body
// or session capability.
type WebSocketHandshakeError struct {
	StatusCode int
	RetryAfter time.Duration
}

func (e *WebSocketHandshakeError) Error() string {
	return fmt.Sprintf("ara websocket: handshake failed with http status %d", e.StatusCode)
}

// OpenControlWebSocket binds Ara's event socket to this adapter-owned session.
// The caller owns the returned connection and must close it when the control
// phase ends. Unbound monitoring sockets are deliberately not supported here.
func (c *Client) OpenControlWebSocket(ctx context.Context, session ControlSession) (*websocket.Conn, error) {
	if ctx == nil {
		return nil, errors.New("ara websocket: context is required")
	}
	if session.sessionID == "" {
		return nil, errors.New("ara websocket: control session is required")
	}
	endpoint, err := controlWebSocketURL(c.gateway.baseURL)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: c.gateway.timeout}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   c.gateway.timeout,
		ResponseHeaderTimeout: c.gateway.timeout,
	}
	defer transport.CloseIdleConnections()
	header := make(http.Header)
	header.Set("X-Ara-Session", session.sessionID)
	header.Set("X-Ara-WS-Version", araWebSocketVersion)
	connection, response, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{
		HTTPHeader: header,
		HTTPClient: &http.Client{
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	})
	if err == nil {
		return connection, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if response != nil {
		failure := &WebSocketHandshakeError{StatusCode: response.StatusCode}
		if response.StatusCode == http.StatusServiceUnavailable {
			if seconds, parseErr := strconv.ParseUint(response.Header.Get("Retry-After"), 10, 32); parseErr == nil {
				failure.RetryAfter = time.Duration(seconds) * time.Second
			}
		}
		return nil, failure
	}
	return nil, errors.New("ara websocket: dial failed")
}

// ResumeControlWebSocket sends Ara's resume cursor as the optional first text
// frame. An empty token explicitly requests a fresh event subscription.
func (c *Client) ResumeControlWebSocket(ctx context.Context, conn *websocket.Conn, token string) error {
	if ctx == nil || conn == nil || len(token) > 128 || (token != "" && !validHeaderValue(token, 128)) {
		return errors.New("ara websocket: invalid resume request")
	}
	frame, err := json.Marshal(struct {
		ResumeToken string `json:"resume_token"`
	}{ResumeToken: token})
	if err != nil {
		return fmt.Errorf("ara websocket: encode resume request: %w", err)
	}
	if err := conn.Write(ctx, websocket.MessageText, frame); err != nil {
		return errors.New("ara websocket: resume request failed")
	}
	return nil
}

// MaintainControlWebSocket reads one session-bound socket, answers Ara's
// application-level heartbeat, and rejects takeover requests so a human holder
// is not displaced. Other event frames are reserved for the T08 event consumer.
func (c *Client) MaintainControlWebSocket(ctx context.Context, conn *websocket.Conn, onHeartbeat func(time.Time), onTakeoverRejected func()) error {
	return c.MaintainControlWebSocketWithEvents(ctx, conn, onHeartbeat, onTakeoverRejected, nil)
}

// MaintainControlWebSocketWithEvents also forwards Ara's sequenced event envelopes.
func (c *Client) MaintainControlWebSocketWithEvents(ctx context.Context, conn *websocket.Conn, onHeartbeat func(time.Time), onTakeoverRejected func(), onEvent func(WebSocketEvent)) error {
	if ctx == nil || conn == nil {
		return errors.New("ara websocket: context and connection are required")
	}
	conn.SetReadLimit(defaultMaxResponseBytes)
	for {
		messageType, payload, err := conn.Read(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errors.New("ara websocket: read failed")
		}
		if messageType != websocket.MessageText {
			continue
		}
		var frame struct {
			Type      string `json:"type"`
			RequestID string `json:"request_id"`
		}
		if err := json.Unmarshal(payload, &frame); err != nil {
			continue
		}
		switch frame.Type {
		case "ping":
			if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"pong"}`)); err != nil {
				return errors.New("ara websocket: heartbeat response failed")
			}
			if onHeartbeat != nil {
				onHeartbeat(time.Now().UTC())
			}
		case "connection.request":
			if frame.RequestID == "" || len(frame.RequestID) > 128 {
				continue
			}
			response, err := json.Marshal(struct {
				Type      string `json:"type"`
				RequestID string `json:"request_id"`
				Action    string `json:"action"`
			}{Type: "connection.response", RequestID: frame.RequestID, Action: "reject"})
			if err != nil {
				return fmt.Errorf("ara websocket: encode takeover response: %w", err)
			}
			if err := conn.Write(ctx, websocket.MessageText, response); err != nil {
				return errors.New("ara websocket: takeover response failed")
			}
			if onTakeoverRejected != nil {
				onTakeoverRejected()
			}
		default:
			if onEvent != nil {
				var header struct {
					Type string `json:"type"`
					Seq  int64  `json:"seq"`
				}
				headerErr := json.Unmarshal(payload, &header)
				if headerErr == nil && header.Type != "" && header.Seq > 0 {
					var envelope struct {
						Type      string         `json:"type"`
						Timestamp string         `json:"ts"`
						Seq       int64          `json:"seq"`
						Payload   jsontext.Value `json:"payload"`
					}
					if err := json.Unmarshal(payload, &envelope); err != nil || len(header.Type) > 128 || envelope.Type != header.Type || envelope.Seq != header.Seq {
						onEvent(WebSocketEvent{Type: "ara.event_gap", Seq: header.Seq, Gap: true})
						continue
					}
					var identity websocketEventPayload
					if envelope.Payload.Kind() != '{' || json.Unmarshal(envelope.Payload, &identity) != nil || invalidEventIdentity(envelope.Timestamp, identity) {
						onEvent(WebSocketEvent{Type: "ara.event_gap", Seq: envelope.Seq, Gap: true})
						continue
					}
					event := WebSocketEvent{Type: envelope.Type, Timestamp: envelope.Timestamp, Seq: envelope.Seq, SequenceID: identity.SequenceID, RunID: identity.RunID, JobID: identity.JobID, FrameID: identity.FrameID, DeviceType: identity.DeviceType, DeviceID: identity.DeviceID, DeviceName: identity.DeviceName, Kind: identity.Kind, Details: identity.Details, Action: identity.Action, DetectedUTC: identity.DetectedUTC, Removed: identity.Removed, State: identity.State, InstructionsCompleted: identity.InstructionsCompleted, InstructionsTotal: identity.InstructionsTotal, CurrentInstructionIndex: identity.CurrentInstructionIndex, FailedInstructionIndex: identity.FailedInstructionIndex, FailedInstructionName: identity.FailedInstructionName, FailureReason: identity.FailureReason}
					if strings.HasPrefix(event.Type, "sequence.") {
						if err := json.Unmarshal(envelope.Payload, &event.RunProgress); err != nil || event.RunProgress.invalid() {
							onEvent(WebSocketEvent{Type: "ara.event_gap", Seq: event.Seq, Gap: true})
							continue
						}
						event.ReasonText = sanitizeProblemText(event.ReasonText)
					}
					if event.Type == "telescope.limit_reached" {
						var limit MountLimit
						if err := json.Unmarshal(envelope.Payload, &limit); err != nil || limit.Limit == "" || len(limit.Limit) > 64 || len(limit.Detail) > 512 || limit.Minutes == nil || *limit.Minutes < 0 || limit.TrackingStopped == nil || limit.RunsPaused == nil || *limit.RunsPaused < 0 {
							onEvent(WebSocketEvent{Type: "ara.event_gap", Seq: event.Seq, Gap: true})
							continue
						}
						limit.Detail = sanitizeProblemText(limit.Detail)
						event.MountLimit = &limit
					}
					if event.Type == "end_night.progress" {
						var p NightProgress
						if err := json.Unmarshal(envelope.Payload, &p); err != nil || len(p.Step) > 64 || len(p.StepState) > 64 || len(p.Detail) > 512 {
							onEvent(WebSocketEvent{Type: "ara.event_gap", Seq: event.Seq, Gap: true})
							continue
						}
						p.Detail = sanitizeProblemText(p.Detail)
						event.Night = &p
					}
					if event.Type == "equipment.filter_wheel.manual_swap" {
						var p ManualSwap
						if err := json.Unmarshal(envelope.Payload, &p); err != nil || len(p.PendingName) > 128 || len(p.CurrentName) > 128 {
							onEvent(WebSocketEvent{Type: "ara.event_gap", Seq: event.Seq, Gap: true})
							continue
						}
						event.Swap = &p
					}
					switch event.Type {
					case "polar_align.stage", "polar_align.correction", "polar_align.checked":
						var p AlignmentProgress
						if err := json.Unmarshal(envelope.Payload, &p); err != nil || len(p.Stage) > 64 || len(p.Axis) > 32 || len(p.Verdict) > 64 || (p.Cause != "" && !refusalToken.MatchString(p.Cause)) {
							onEvent(WebSocketEvent{Type: "ara.event_gap", Seq: event.Seq, Gap: true})
							continue
						}
						event.Alignment = &p
					}
					switch event.Type {
					case "tracking_probe.started", "tracking_probe.rung_complete", "tracking_probe.completed":
						var p TrackingProbe
						if err := json.Unmarshal(envelope.Payload, &p); err != nil || len(p.Target) > 256 || len(p.Source) > 64 {
							onEvent(WebSocketEvent{Type: "ara.event_gap", Seq: event.Seq, Gap: true})
							continue
						}
						event.Probe = &p
					case "profile.updated":
						var p struct {
							Section string `json:"section"`
						}
						if err := json.Unmarshal(envelope.Payload, &p); err != nil || len(p.Section) > 64 {
							onEvent(WebSocketEvent{Type: "ara.event_gap", Seq: event.Seq, Gap: true})
							continue
						}
						event.Section = p.Section
					}
					if isExposureEvent(envelope.Type) {
						var exposure ExposureEventContext
						if json.Unmarshal(envelope.Payload, &exposure) != nil || invalidExposureContext(exposure) {
							onEvent(WebSocketEvent{Type: "ara.event_gap", Seq: envelope.Seq, Gap: true})
							continue
						}
						event.Exposure = &exposure
					}
					if isGuiderEvent(envelope.Type) {
						var guider GuiderEventContext
						if err := json.Unmarshal(envelope.Payload, &guider); err != nil || invalidGuiderContext(guider) || len(guider.Operation) > 64 || safeRequestID(guider.OperationID) != guider.OperationID || !validGuideCompletion(event.Type, guider) {
							onEvent(WebSocketEvent{Type: "ara.event_gap", Seq: envelope.Seq, Gap: true})
							continue
						}
						guider.Error = sanitizeProblemText(guider.Error)
						event.Guider = &guider
					}
					if isAutofocusEvent(envelope.Type) {
						var autofocus AutofocusEventContext
						if err := json.Unmarshal(envelope.Payload, &autofocus); err != nil || invalidAutofocusContext(autofocus) {
							onEvent(WebSocketEvent{Type: "ara.event_gap", Seq: envelope.Seq, Gap: true})
							continue
						}
						event.Autofocus = &autofocus
					}
					onEvent(event)
				} else {
					var resume struct {
						Code string `json:"code"`
					}
					if err := json.Unmarshal(payload, &resume); err == nil && resume.Code == "resume_token_expired" {
						onEvent(WebSocketEvent{Type: "ara.resume_gap", Gap: true})
					}
				}
			}
		}
	}
}

func isExposureEvent(eventType string) bool {
	switch eventType {
	case "camera.exposure_started", "camera.exposure_complete", "camera.exposure_failed":
		return true
	default:
		return false
	}
}

func isGuiderEvent(eventType string) bool {
	switch eventType {
	case "guider.step", "guider.event", "guider.operation_complete", "guider.dither_complete":
		return true
	}
	return false
}

func isAutofocusEvent(eventType string) bool { return strings.HasPrefix(eventType, "autofocus.") }

func invalidEventIdentity(timestamp string, payload websocketEventPayload) bool {
	return len(timestamp) > 64 || len(payload.SequenceID) > 256 || len(payload.RunID) > 256 || len(payload.JobID) > 256 || len(payload.FrameID) > 256 || len(payload.DeviceType) > 64 || len(payload.DeviceID) > 256 || len(payload.DeviceName) > 256 || len(payload.Kind) > 64 || len(payload.Details) > 512 || len(payload.Action) > 64 || len(payload.DetectedUTC) > 64 || len(payload.State) > 64 || len(payload.FailedInstructionName) > 256 || len(payload.FailureReason) > 512 || payload.InstructionsCompleted < 0 || payload.InstructionsTotal < 0 || (payload.CurrentInstructionIndex != nil && *payload.CurrentInstructionIndex < 0) || (payload.FailedInstructionIndex != nil && *payload.FailedInstructionIndex < 0)
}

func invalidExposureContext(payload ExposureEventContext) bool {
	return len(payload.FrameID) > 256 || len(payload.Kind) > 64 || len(payload.FilterName) > 128 || len(payload.StartedUTC) > 64 || len(payload.Reason) > 512 ||
		(payload.ExposureSec != nil && (*payload.ExposureSec <= 0 || *payload.ExposureSec > 86400)) ||
		(payload.ElapsedMS != nil && (*payload.ElapsedMS < 0 || *payload.ElapsedMS > 86_400_000))
}

func invalidGuiderContext(payload GuiderEventContext) bool {
	return len(payload.Kind) > 64 || len(payload.Error) > 512 ||
		(payload.Frame != nil && (*payload.Frame < 0 || *payload.Frame > 1_000_000_000)) ||
		invalidFloat(payload.TimeSec, 1_000_000_000) || invalidFloat(payload.RARawPX, 1_000_000_000) ||
		invalidFloat(payload.DecRawPX, 1_000_000_000) || invalidFloat(payload.RAArcsec, 1_000_000_000) ||
		invalidFloat(payload.DecArcsec, 1_000_000_000) || invalidFloat(payload.RADurationMS, 1_000_000_000) ||
		invalidFloat(payload.DecDurationMS, 1_000_000_000) || invalidFloat(payload.PixelScaleArcsec, 1_000_000_000) ||
		invalidFloat(payload.StarMass, 1_000_000_000) || invalidFloat(payload.SNR, 1_000_000_000) ||
		invalidFloat(payload.DXPX, 1_000_000_000) || invalidFloat(payload.DYPX, 1_000_000_000) ||
		invalidFloat(payload.DistancePX, 1_000_000_000) || invalidFloat(payload.SettleTimeSec, 1_000_000_000) ||
		(payload.Status != nil && (*payload.Status < 0 || *payload.Status > 65535))
}

func invalidAutofocusContext(payload AutofocusEventContext) bool {
	if len(payload.Mode) > 32 || len(payload.Phase) > 32 || len(payload.Algorithm) > 64 || len(payload.Severity) > 32 || len(payload.Reason) > 512 {
		return true
	}
	for _, value := range []*int{payload.StepIndex, payload.ShotIndex, payload.Position, payload.Stars, payload.StarsUsed, payload.TotalSteps, payload.FinalPosition, payload.FinalStars, payload.Probes, payload.RestoredPosition} {
		if value != nil && (*value < 0 || *value > 1_000_000_000) {
			return true
		}
	}
	for _, value := range []*float64{payload.HFR, payload.RSquared, payload.BestPosition, payload.PredictedHFR, payload.FinalHFR, payload.DurationSeconds, payload.OffsetPercent, payload.DirectionDegrees} {
		if invalidFloat(value, 1_000_000_000) {
			return true
		}
	}
	return payload.DurationSeconds != nil && *payload.DurationSeconds < 0 ||
		payload.DirectionDegrees != nil && (*payload.DirectionDegrees < 0 || *payload.DirectionDegrees > 360)
}

func invalidFloat(value *float64, limit float64) bool {
	return value != nil && (math.IsNaN(*value) || math.IsInf(*value, 0) || math.Abs(*value) > limit)
}

func controlWebSocketURL(baseURL string) (string, error) {
	endpoint, err := url.Parse(baseURL)
	if err != nil || endpoint == nil {
		return "", errors.New("ara websocket: invalid base url")
	}
	switch endpoint.Scheme {
	case "http":
		endpoint.Scheme = "ws"
	case "https":
		endpoint.Scheme = "wss"
	default:
		return "", errors.New("ara websocket: base url must use http or https")
	}
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/ws"
	endpoint.RawPath = ""
	endpoint.RawQuery = ""
	endpoint.Fragment = ""
	return endpoint.String(), nil
}

// RunProgress holds Ara's optional sequence execution context.
type RunProgress struct {
	ReasonCode     string        `json:"reason_code,omitempty"`
	ReasonText     string        `json:"reason_text,omitempty"`
	Progress       *float64      `json:"current_instruction_progress,omitzero"`
	WaitSeconds    *int          `json:"meridian_wait_seconds_left,omitzero"`
	StopAfterFrame *bool         `json:"stop_after_frame,omitzero"`
	PlanFramesDone *int          `json:"plan_frames_done,omitzero"`
	Block          string        `json:"current_block_name,omitempty"`
	Flip           *MeridianFlip `json:"meridian_flip,omitzero"`
}

// MeridianFlip describes the active target's next flip.
type MeridianFlip struct {
	ExpectedUTC string `json:"expected_utc,omitempty"`
	State       string `json:"state,omitempty"`
	Target      string `json:"target,omitempty"`
}

func (p RunProgress) invalid() bool {
	return len(p.ReasonCode) > 64 || len(p.ReasonText) > 512 || len(p.Block) > 256 ||
		p.Progress != nil && (*p.Progress < 0 || *p.Progress > 1) || p.WaitSeconds != nil && *p.WaitSeconds < 0 ||
		p.PlanFramesDone != nil && *p.PlanFramesDone < 0 || p.Flip != nil && (len(p.Flip.State) > 64 || len(p.Flip.Target) > 256 || len(p.Flip.ExpectedUTC) > 64)
}

// MountLimit reports a meridian safety stop and its observed effects.
type MountLimit struct {
	Limit           string `json:"limit"`
	Minutes         *int   `json:"minutes"`
	TrackingStopped *bool  `json:"tracking_stopped"`
	RunsPaused      *int   `json:"runs_paused"`
	Detail          string `json:"detail"`
}

// NightProgress reports a single step of the server-owned shutdown routine.
type NightProgress struct {
	Step        string `json:"step,omitempty"`
	StepState   string `json:"step_state,omitempty"`
	Detail      string `json:"detail,omitempty"`
	Cancellable bool   `json:"cancellable"`
}

// ManualSwap distinguishes a requested position from an installed filter.
type ManualSwap struct {
	PendingSlot *int32 `json:"pending_slot,omitzero"`
	PendingName string `json:"pending_name,omitempty"`
	CurrentSlot *int32 `json:"current_slot,omitzero"`
	CurrentName string `json:"current_name,omitempty"`
}

// AlignmentProgress keeps phase, correction and verification measurements.
type AlignmentProgress struct {
	Cause            string   `json:"cause,omitempty"`
	Stage            string   `json:"stage,omitempty"`
	Done             *int32   `json:"check_solves_done,omitzero"`
	Total            *int32   `json:"check_solves_total,omitzero"`
	Axis             string   `json:"axis,omitempty"`
	Arcmin           *float64 `json:"arcmin,omitzero"`
	Verdict          string   `json:"verdict,omitempty"`
	ErrorArcmin      *float64 `json:"fine_error_arcmin,omitzero"`
	TotalErrorArcmin *float64 `json:"total_error_arcmin,omitzero"`
}

// TrackingProbe reports a bounded summary of the unguided exposure probe.
type TrackingProbe struct {
	Target   string   `json:"target,omitempty"`
	Prior    *float64 `json:"prior_seconds,omitzero"`
	Index    *int32   `json:"rung_index,omitzero"`
	Exposure *float64 `json:"exposure_seconds,omitzero"`
	Usable   *bool    `json:"usable,omitzero"`
	Passed   *bool    `json:"passed,omitzero"`
	Ceiling  *float64 `json:"ceiling_seconds,omitzero"`
	Source   string   `json:"source,omitempty"`
}

func validGuideCompletion(event string, g GuiderEventContext) bool {
	switch event {
	case "guider.operation_complete":
		return g.OK != nil && g.OperationID != "" && isGuiderOperation(g.Operation)
	case "guider.dither_complete":
		return g.OK != nil
	}
	return true
}
