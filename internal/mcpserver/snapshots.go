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
	register("get_rotator_status", "Read rotator connection and motion state, with mechanical and sky angles in degrees.", func(ctx context.Context, id string) (jsontext.Value, ara.Result, error) {
		return client.GetDeviceStatusWithRequestID(ctx, ara.DeviceRotator, id)
	})
	register("get_preflight_checklist", "Read today's Ara readiness checks, warnings, UTC flip estimates and site-local unattended window. Start checks still apply.", client.PreflightChecklist)
	register("get_mount_verification", "Read plate-solve availability and camera choice without moving or syncing the mount.", client.MountVerification)
	register("get_end_night_status", "Read end-of-night steps and cancellation status.", client.EndNightStatus)
}
