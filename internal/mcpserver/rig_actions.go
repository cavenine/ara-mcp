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
	registerCheckedRigCommand(tools, "set_dome_follow", "Turn automatic dome following on or off. Enabling can rotate the dome.", MutationManual, tools.follow)
	registerCheckedRigCommand(tools, "set_tracking_rate", "Select an advertised tracking rate on the connected telescope. Does not turn tracking on.", MutationManual, tools.tracking)
	registerCheckedRigCommand(tools, "confirm_installed_filter", "Report a physical manual filter installation only after the operator confirms it. Can move focus and release a waiting sequence. Supply sequence_id and expected_run_id during a run.", MutationNormal, func(ctx context.Context, i installedInput) (rigCall, error) {
		if !i.Confirmed {
			return nil, errInvalidArgument
		}
		if err := tools.checkSwap(ctx, i.swapInput); err != nil {
			return nil, err
		}
		return func(ctx context.Context, id string) (jsontext.Value, ara.Result, error) {
			return client.InstalledFilter(ctx, i.Position, id)
		}, nil
	})
	registerCheckedRigCommand(tools, "end_night", "End an idle imaging session. Ara stops guiding and tracking, disconnects devices and warms the cooler. Choose leave, home or park for the mount. Host stays on. Observe get_end_night_status.", MutationManual, func(ctx context.Context, i endNightInput) (rigCall, error) {
		if i.Mount != "leave" && i.Mount != "home" && i.Mount != "park" {
			return nil, errInvalidArgument
		}
		if err := client.CheckEndNightReady(ctx, requestID(ctx)); err != nil {
			return nil, err
		}
		return func(ctx context.Context, id string) (jsontext.Value, ara.Result, error) {
			return client.EndNight(ctx, i.Mount, id)
		}, nil
	})
	tools.simple("verify_mount_position", "Take one plate solve to check mount position. Ara can restore trust if the sky and pier agree. Does not move or sync. Inspect mutation.solve_outcome, including on replay.", MutationManual, client.VerifyMount)
	tools.simple("halt_focuser", "Interrupt focuser motion. Read get_rig_context to check focuser motion.", MutationInterrupt, client.HaltFocuser)
	tools.simple("halt_rotator", "Interrupt rotator motion. Read get_rotator_status after acceptance.", MutationInterrupt, client.HaltRotator)
	registerCheckedRigCommand(tools, "cancel_end_night", "Cancel the specified active End Night at the next step boundary. Already completed actions stay in effect.", MutationInterrupt, func(ctx context.Context, i cancelNightInput) (rigCall, error) {
		if err := client.CheckEndNightRun(ctx, i.ExpectedRunID, requestID(ctx)); err != nil {
			return nil, err
		}
		return func(ctx context.Context, id string) (jsontext.Value, ara.Result, error) {
			return client.CancelEndNight(ctx, i.ExpectedRunID, id)
		}, nil
	})
	registerCheckedRigCommand(tools, "cancel_filter_swap", "Cancel the pending manual swap at position. This can fail a waiting instruction. Supply sequence_id and expected_run_id during a run.", MutationNormal, func(ctx context.Context, i swapInput) (rigCall, error) {
		return client.CancelFilterSwap, tools.checkSwap(ctx, i)
	})
}

type rigCall func(context.Context, string) (jsontext.Value, ara.Result, error)

func (r rigTools) simple(name, description string, kind MutationKind, call rigCall) {
	registerRigCommand(r, name, description, kind, func(_ rigIDs) (rigCall, error) { return call, nil })
}

func registerRigCommand[I interface{ ids() rigIDs }](r rigTools, name, description string, kind MutationKind, prepare func(I) (rigCall, error)) {
	registerCheckedRigCommand(r, name, description, kind, func(_ context.Context, input I) (rigCall, error) { return prepare(input) })
}

func registerCheckedRigCommand[I interface{ ids() rigIDs }](r rigTools, name, description string, kind MutationKind, prepare func(context.Context, I) (rigCall, error)) {
	addTool(r.server, r.instrumentation, &mcp.Tool{Name: name, Description: description,
		OutputSchema: objectSchema(map[string]*jsonschema.Schema{"mutation": sequenceMutationSchema().Properties["mutation"], "response": {Type: "object", AdditionalProperties: &jsonschema.Schema{}}}, "mutation"),
		Annotations:  &mcp.ToolAnnotations{OpenWorldHint: new(false)}}, func(ctx context.Context, _ *mcp.CallToolRequest, input I) (rigResult, error) {
		args, err := json.Marshal(input)
		if err != nil {
			return rigResult{}, err
		}
		ids := input.ids()
		req := MutationRequest{ControlID: ids.ControlID, IntentID: ids.IntentID, Operation: name, Arguments: args, Kind: kind}
		if kind == MutationManual {
			req.Preflight = func(ctx context.Context) (RunSnapshot, error) { return currentRunSnapshot(ctx, r.client), nil }
		}
		var call rigCall
		req.Check = func(ctx context.Context) error {
			var err error
			call, err = prepare(ctx, input)
			return err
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

type cancelNightInput struct {
	rigIDs
	ExpectedRunID string `json:"expected_run_id" jsonschema:"End Night run_id to cancel"`
}

type endNightInput struct {
	rigIDs
	Mount string `json:"mount" jsonschema:"leave turns tracking off in place. home and park move the mount."`
}

type swapInput struct {
	rigIDs
	Position      int32  `json:"position" jsonschema:"Expected zero-based pending manual filter slot"`
	SequenceID    string `json:"sequence_id,omitempty"`
	ExpectedRunID string `json:"expected_run_id,omitempty"`
}

func (r rigTools) checkSwap(ctx context.Context, i swapInput) error {
	if i.Position < 0 {
		return errInvalidArgument
	}
	scope := currentRunSnapshot(ctx, r.client)
	if !scope.Known {
		return errRunStateUnknown
	}
	if scope.ActiveRun || i.SequenceID != "" || i.ExpectedRunID != "" {
		id, err := normalizeSequenceID(i.SequenceID)
		if err != nil {
			return errInvalidArgument
		}
		expected, err := normalizeSequenceID(i.ExpectedRunID)
		if err != nil {
			return errInvalidArgument
		}
		data, _, err := r.client.GetSequenceStateWithRequestID(ctx, id, requestID(ctx))
		if err != nil {
			return err
		}
		run, err := decodeSequenceRun(data)
		if err != nil || !scope.ActiveRun || run.SequenceID != id || run.RunID != expected || !activeRunState(run.State) {
			return errStaleRunID
		}
	}
	data, err := readConnectedDevice(ctx, r.client, ara.DeviceFilterWheel)
	if err != nil {
		return err
	}
	var wheel struct {
		Manual  bool `json:"manual"`
		Runtime struct {
			Pending *int32 `json:"pending_slot"`
			State   string `json:"state"`
		} `json:"runtime"`
	}
	if json.Unmarshal(data, &wheel) != nil || !wheel.Manual || wheel.Runtime.State != "awaiting_user" || wheel.Runtime.Pending == nil || *wheel.Runtime.Pending != i.Position {
		return fmt.Errorf("%w: manual filter prompt no longer matches", errEquipmentUnavailable)
	}
	return nil
}

type installedInput struct {
	swapInput
	Confirmed bool `json:"operator_confirmed" jsonschema:"True only when the operator confirms the installed filter"`
}

type trackingInput struct {
	rigIDs
	Rate string `json:"rate" jsonschema:"Sidereal, Lunar, Solar or King"`
}

func (r rigTools) tracking(ctx context.Context, i trackingInput) (rigCall, error) {
	switch i.Rate {
	case "Sidereal", "Lunar", "Solar", "King":
	default:
		return nil, errInvalidArgument
	}

	data, err := readConnectedDevice(ctx, r.client, ara.DeviceTelescope)
	if err != nil {
		return nil, err
	}
	var mount struct {
		Capabilities struct {
			Rates []string `json:"supported_sidereal_rates"`
		} `json:"capabilities"`
	}
	if json.Unmarshal(data, &mount) != nil || !slices.Contains(mount.Capabilities.Rates, i.Rate) {
		return nil, errUnsupportedEquipment
	}
	return func(ctx context.Context, id string) (jsontext.Value, ara.Result, error) {
		return r.client.TrackingRate(ctx, i.Rate, id)
	}, nil
}

type followInput struct {
	rigIDs
	Enabled bool `json:"enabled"`
}

func (r rigTools) follow(ctx context.Context, i followInput) (rigCall, error) {
	if i.Enabled {
		data, err := readConnectedDevice(ctx, r.client, ara.DeviceDome)
		if err != nil {
			return nil, err
		}
		var dome struct {
			Capabilities struct {
				CanSetAzimuth bool `json:"can_set_azimuth"`
			} `json:"capabilities"`
		}
		if json.Unmarshal(data, &dome) != nil || !dome.Capabilities.CanSetAzimuth {
			return nil, errUnsupportedEquipment
		}
	}
	return func(ctx context.Context, id string) (jsontext.Value, ara.Result, error) {
		return r.client.DomeFollow(ctx, i.Enabled, id)
	}, nil
}
