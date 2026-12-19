// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mcpserver

import (
	"context"
	"encoding/json/jsontext"
	"errors"

	"github.com/cavenine/ara-mcp/internal/ara"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerSnapshots(server *mcp.Server, instrumentation toolInstrumentation, client *ara.Client) {
	preview := func(name, description string, source ara.PreviewSource) {
		registerImageTool(server, instrumentation, &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}}, func(ctx context.Context, _ struct{}) ([]byte, any, error) {
			b, err := client.RigPreview(ctx, source, requestID(ctx))
			return b, struct {
				Available bool `json:"available"`
				Size      int  `json:"size_bytes"`
			}{len(b) > 0, len(b)}, err
		})
	}
	preview("get_bahtinov_frame", "Read a bounded mask focus JPEG. Check state for crop coordinates.", ara.MaskPreview)
	preview("get_session_stack_frame", "Get a bounded Session stack JPEG, unavailable before a frame is ready.", ara.SessionPreview)
	preview("get_liveview_stack_frame", "Get a bounded LiveView stack JPEG, unavailable before a frame is ready.", ara.LiveViewPreview)
	register := func(name, description string, read func(context.Context, string) (jsontext.Value, ara.Result, error)) {
		addTool(server, instrumentation, &mcp.Tool{Name: name, Description: description, OutputSchema: &jsonschema.Schema{Type: "object", AdditionalProperties: &jsonschema.Schema{}}, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (jsontext.Value, error) {
			data, _, err := read(ctx, requestID(ctx))
			if err != nil {
				return nil, err
			}
			if data.Kind() != '{' {
				return nil, errors.New("expected an Ara snapshot object")
			}
			return data, nil
		})
	}
	register("get_preflight_checklist", "Read today's Ara readiness checks, warnings, UTC flip estimates and site-local unattended window. Start checks still apply.", client.PreflightChecklist)
	register("get_mount_verification", "Read plate-solve availability and camera choice without moving or syncing the mount.", client.MountVerification)
	register("get_end_night_status", "Read end-of-night steps and cancellation status.", client.EndNightStatus)
	register("get_autofocus_step_size", "Read next autofocus step size in focuser steps and its source.", client.AutofocusStepSize)
	register("get_bahtinov_state", "Read the mask focus loop status and frame dimensions in pixels.", client.BahtinovState)
	register("get_filter_offset_calibration", "Read pending filter focus offsets in focuser steps and per-filter results.", client.FilterOffsetState)
	register("get_liveview_stack", "Read liveview stacking counts and status.", client.LiveViewStackStatus)
	register("get_session_stack", "Read session stacking counts and status.", client.SessionStackStatus)
}
