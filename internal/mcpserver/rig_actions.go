// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mcpserver

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"

	"github.com/cavenine/ara-mcp/internal/ara"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type rigIDs struct {
	ControlID string `json:"control_id" jsonschema:"Current control ID from begin_control"`
	IntentID  string `json:"intent_id" jsonschema:"Stable identifier for this logical command"`
}

func (i rigIDs) ids() rigIDs { return i }

type rigResult struct {
	Mutation MutationReceipt `json:"mutation"`
	Response jsontext.Value  `json:"response,omitempty"`
}

type rigTools struct {
	server          *mcp.Server
	instrumentation toolInstrumentation
	client          *ara.Client
	control         *ControlManager
}

func registerRigTools(server *mcp.Server, instrumentation toolInstrumentation, client *ara.Client, control *ControlManager) {
	tools := rigTools{server, instrumentation, client, control}
	registerRigCommand(tools, "start_filter_offset_calibration", "Run autofocus across selected filters. Inspect the job and calibration results before explicitly saving.", MutationManual, func(i struct {
		rigIDs
		ara.OffsetSelection
	}) (rigCall, error) {
		if len(i.Positions) == 0 || len(i.Positions) > 64 || slices.Min(i.Positions) < 0 {
			return nil, errInvalidArgument
		}
		return func(ctx context.Context, id string) (jsontext.Value, ara.Result, error) {
			return client.StartOffsets(ctx, i.OffsetSelection, id)
		}, nil
	})
	registerRigCommand(tools, "pick_bahtinov_star", "Pick a star by nonnegative x and y pixels in the full binned frame. Account for any preview crop.", MutationManual, func(i struct {
		rigIDs
		ara.MaskPixel
	}) (rigCall, error) {
		if i.X < 0 || i.Y < 0 {
			return nil, errInvalidArgument
		}
		return func(ctx context.Context, id string) (jsontext.Value, ara.Result, error) {
			return client.PickMaskStar(ctx, i.MaskPixel, id)
		}, nil
	})
	registerRigCommand(tools, "start_bahtinov_focus", "Start repeated exposures with the Bahtinov mask installed. Stop the loop before removing it.", MutationManual, func(i struct {
		rigIDs
		ara.MaskSettings
	}) (rigCall, error) {
		if !finite(i.Exposure) || i.Exposure < 0.05 || i.Exposure > 30 || i.Binning < 1 || i.Binning > 4 {
			return nil, errInvalidArgument
		}
		return func(ctx context.Context, id string) (jsontext.Value, ara.Result, error) {
			return client.StartMaskFocus(ctx, i.MaskSettings, id)
		}, nil
	})
	registerRigCommand(tools, "set_dome_follow", "Turn automatic dome following on or off. Enabling can rotate the dome.", MutationManual, tools.follow)
	registerRigCommand(tools, "set_tracking_rate", "Select an advertised tracking rate on the connected telescope. Does not turn tracking on.", MutationManual, tools.tracking)
	registerRigCommand(tools, "confirm_installed_filter", "Report a physical manual filter installation only after the operator confirms it. Can release a waiting sequence.", MutationNormal, func(i installedInput) (rigCall, error) {
		if !i.Confirmed || i.Position < 0 {
			return nil, errInvalidArgument
		}
		return func(ctx context.Context, id string) (jsontext.Value, ara.Result, error) {
			return client.InstalledFilter(ctx, i.Position, id)
		}, nil
	})
	registerRigCommand(tools, "end_night", "End an idle imaging session. Ara stops guiding and tracking, disconnects devices and warms the cooler. Choose leave, home or park for the mount. Host stays on. Observe get_end_night_status.", MutationManual, func(i endNightInput) (rigCall, error) {
		if i.Mount != "leave" && i.Mount != "home" && i.Mount != "park" {
			return nil, errInvalidArgument
		}
		return func(ctx context.Context, id string) (jsontext.Value, ara.Result, error) {
			return client.EndNight(ctx, i.Mount, id)
		}, nil
	})
	tools.simple("verify_mount_position", "Take one plate solve to check mount position. Ara can restore trust if the sky and pier agree. Does not move or sync. Inspect response.outcome.", MutationManual, client.VerifyMount)
	tools.simple("halt_focuser", "Interrupt focuser motion. Read device state to confirm the halt.", MutationInterrupt, client.HaltFocuser)
	tools.simple("halt_rotator", "Interrupt rotator motion. Check device state after acceptance.", MutationInterrupt, client.HaltRotator)
	tools.simple("cancel_end_night", "Request cancellation at the next step boundary. Already completed actions stay in effect.", MutationInterrupt, client.CancelEndNight)
	tools.simple("cancel_filter_swap", "Cancel the pending manual filter prompt without reporting a physical installation.", MutationNormal, client.CancelFilterSwap)
	tools.simple("stop_bahtinov_focus", "Stop the mask focus loop before removing the mask.", MutationManual, client.StopBahtinov)
	tools.simple("cancel_filter_offset_calibration", "Request cancellation of filter offset calibration. Observe status.", MutationManual, client.CancelOffsets)
	tools.simple("save_filter_offset_calibration", "Explicitly save finished offsets after reviewing measurements.", MutationManual, client.SaveOffsets)
	tools.simple("discard_filter_offset_calibration", "Discard pending measured offsets without saving them.", MutationManual, client.DiscardOffsets)
	tools.simple("start_liveview_stack", "Start the liveview stack in Ara. Reset clears accumulated frames. Check stack status after acceptance.", MutationNormal, client.StartLiveViewStack)
	tools.simple("reset_liveview_stack", "Reset the liveview stack in Ara. Reset clears accumulated frames. Check stack status after acceptance.", MutationNormal, client.ResetLiveViewStack)
	tools.simple("stop_liveview_stack", "Stop the liveview stack in Ara. Reset clears accumulated frames. Check stack status after acceptance.", MutationNormal, client.StopLiveViewStack)
	tools.simple("start_session_stack", "Start the session stack in Ara. Reset clears accumulated frames. Check stack status after acceptance.", MutationNormal, client.StartSessionStack)
	tools.simple("reset_session_stack", "Reset the session stack in Ara. Reset clears accumulated frames. Check stack status after acceptance.", MutationNormal, client.ResetSessionStack)
	tools.simple("stop_session_stack", "Stop the session stack in Ara. Reset clears accumulated frames. Check stack status after acceptance.", MutationNormal, client.StopSessionStack)
	tools.simple("stop_polar_correction", "Request a halt to motorized polar correction. Observe the next status.", MutationInterrupt, client.StopCorrection)
	tools.simple("resume_polar_correction", "Explicitly resume motorized polar correction. This can move both axes.", MutationManual, client.ResumeCorrection)
	tools.simple("home_polar_aligner", "Move the polar aligner to its home position. Verify clearance first.", MutationManual, client.HomeAligner)
	tools.simple("stop_polar_aligner", "Request a stop on both polar aligner axes. Check status after acceptance.", MutationInterrupt, client.StopAligner)
}

type rigCall func(context.Context, string) (jsontext.Value, ara.Result, error)

func (r rigTools) simple(name, description string, kind MutationKind, call rigCall) {
	registerRigCommand(r, name, description, kind, func(_ rigIDs) (rigCall, error) { return call, nil })
}

func registerRigCommand[I interface{ ids() rigIDs }](r rigTools, name, description string, kind MutationKind, prepare func(I) (rigCall, error)) {
	addTool(r.server, r.instrumentation, &mcp.Tool{Name: name, Description: description,
		OutputSchema: objectSchema(map[string]*jsonschema.Schema{"mutation": sequenceMutationSchema().Properties["mutation"], "response": {Type: "object", AdditionalProperties: &jsonschema.Schema{}}}, "mutation"),
		Annotations:  &mcp.ToolAnnotations{OpenWorldHint: new(false)}}, func(ctx context.Context, _ *mcp.CallToolRequest, input I) (rigResult, error) {
		call, err := prepare(input)
		if err != nil {
			return rigResult{}, fmt.Errorf("%w: %w", errInvalidArgument, err)
		}
		args, err := json.Marshal(input)
		if err != nil {
			return rigResult{}, err
		}
		ids := input.ids()
		req := MutationRequest{ControlID: ids.ControlID, IntentID: ids.IntentID, Operation: name, Arguments: args, Kind: kind}
		if kind == MutationManual {
			req.Preflight = func(ctx context.Context) (RunSnapshot, error) { return currentRunSnapshot(ctx, r.client), nil }
		}
		var output rigResult
		receipt, err := r.control.DispatchMutation(ctx, req, func(ctx context.Context) (MutationReceipt, error) {
			body, result, err := call(ctx, requestID(ctx))
			if err == nil {
				output.Response = body
			}
			return araMutationReceipt(result, err), err
		})
		if err != nil && receipt.Outcome != ara.OutcomeUnknown {
			return rigResult{}, fmt.Errorf("Ara %s failed: %w", name, err)
		}
		output.Mutation = receipt
		return output, nil
	})
}

type endNightInput struct {
	rigIDs
	Mount string `json:"mount" jsonschema:"leave turns tracking off in place. home and park move the mount."`
}

type installedInput struct {
	rigIDs
	Position  int32 `json:"position" jsonschema:"Zero-based physical filter slot"`
	Confirmed bool  `json:"operator_confirmed" jsonschema:"True only when the operator confirms the installed filter"`
}

type trackingInput struct {
	rigIDs
	Rate string `json:"rate" jsonschema:"Sidereal, Lunar, Solar or King"`
}

func (r rigTools) tracking(i trackingInput) (rigCall, error) {
	switch i.Rate {
	case "Sidereal", "Lunar", "Solar", "King":
	default:
		return nil, errInvalidArgument
	}
	return func(ctx context.Context, id string) (jsontext.Value, ara.Result, error) {
		data, err := readConnectedDevice(ctx, r.client, ara.DeviceTelescope)
		if err != nil {
			return nil, ara.Result{Outcome: ara.OutcomeFailed}, err
		}
		var mount struct {
			Capabilities struct {
				Rates []string `json:"supported_sidereal_rates"`
			} `json:"capabilities"`
		}
		if json.Unmarshal(data, &mount) != nil || !slices.Contains(mount.Capabilities.Rates, i.Rate) {
			return nil, ara.Result{Outcome: ara.OutcomeFailed}, errUnsupportedEquipment
		}
		return r.client.TrackingRate(ctx, i.Rate, id)
	}, nil
}

type followInput struct {
	rigIDs
	Enabled bool `json:"enabled"`
}

func (r rigTools) follow(i followInput) (rigCall, error) {
	return func(ctx context.Context, id string) (jsontext.Value, ara.Result, error) {
		data, err := readConnectedDevice(ctx, r.client, ara.DeviceDome)
		if err != nil {
			return nil, ara.Result{Outcome: ara.OutcomeFailed}, err
		}
		var dome struct {
			Capabilities struct {
				CanSetAzimuth bool `json:"can_set_azimuth"`
			} `json:"capabilities"`
		}
		if i.Enabled && (json.Unmarshal(data, &dome) != nil || !dome.Capabilities.CanSetAzimuth) {
			return nil, ara.Result{Outcome: ara.OutcomeFailed}, errUnsupportedEquipment
		}
		return r.client.DomeFollow(ctx, i.Enabled, id)
	}, nil
}
