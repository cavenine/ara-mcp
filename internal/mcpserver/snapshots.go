// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mcpserver

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/cavenine/ara-mcp/internal/ara"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerSnapshots(server *mcp.Server, instrumentation toolInstrumentation, client *ara.Client) {
	addTool(server, instrumentation, &mcp.Tool{Name: "get_album_frames", Description: "Read up to 500 light frames updated since a UTC instant, 512 KiB maximum. J2000 coordinates in degrees and exposures in seconds. Narrow the interval on overflow.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}}, func(ctx context.Context, _ *mcp.CallToolRequest, i struct {
		Since string `json:"since" jsonschema:"RFC3339 timestamp in UTC"`
	}) (ara.Album, error) {
		since, err := time.Parse(time.RFC3339Nano, i.Since)
		if err != nil {
			return ara.Album{}, errInvalidArgument
		}
		return client.AlbumFrames(ctx, since.UTC().Format(time.RFC3339Nano), requestID(ctx))
	})
	addTool(server, instrumentation, &mcp.Tool{Name: "get_equipment_identity", Description: "Read last-seen gear names and UTC timestamps by slot. Device identifiers are omitted.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (ara.GearIdentity, error) {
		return client.EquipmentIdentity(ctx, requestID(ctx))
	})
	addTool(server, instrumentation, &mcp.Tool{Name: "get_storage_contents", Description: "Read frame counts and latest frame-file modification time in UTC for one storage UUID. May scan the drive.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}}, func(ctx context.Context, _ *mcp.CallToolRequest, i struct {
		UUID string `json:"uuid"`
	}) (ara.StorageCounts, error) {
		if !validIntentID(i.UUID) || strings.ContainsAny(i.UUID, "/\\") {
			return ara.StorageCounts{}, errInvalidArgument
		}
		return client.StorageContents(ctx, i.UUID, requestID(ctx))
	})
	addTool(server, instrumentation, &mcp.Tool{Name: "resolve_target", Description: "Resolve an astronomical name to J2000 degrees. Ara may send this name to SIMBAD on a local miss.", OutputSchema: &jsonschema.Schema{Type: "object", AdditionalProperties: &jsonschema.Schema{}}, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(true)}}, func(ctx context.Context, _ *mcp.CallToolRequest, i struct {
		Name string `json:"name"`
	}) (jsontext.Value, error) {
		name := strings.TrimSpace(i.Name)
		if name == "" || len(name) > 128 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return nil, errInvalidArgument
		}
		return client.ResolveTarget(ctx, name, requestID(ctx))
	})
	addTool(server, instrumentation, &mcp.Tool{Name: "get_guider_residuals", Description: "Read the latest 20 polar alignment estimates from guiding, errors in arcminutes and drift in arcseconds per minute.", OutputSchema: objectSchema(map[string]*jsonschema.Schema{"items": {Type: "array", Items: &jsonschema.Schema{Type: "object", AdditionalProperties: &jsonschema.Schema{}}}}, "items"), Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (ara.Residuals, error) {
		return client.GuideResiduals(ctx, requestID(ctx))
	})
	preview := func(name, description string, source ara.PreviewSource) {
		registerImageTool(server, instrumentation, &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}}, func(ctx context.Context, _ struct{}) ([]byte, any, error) {
			b, seq, err := client.RigPreview(ctx, source, requestID(ctx))
			return b, struct {
				Available bool   `json:"available"`
				Size      int    `json:"size_bytes"`
				FrameSeq  *int64 `json:"frame_seq,omitempty"`
			}{len(b) > 0, len(b), seq}, err
		})
	}
	preview("get_bahtinov_frame", "Read a bounded mask focus JPEG. Match frame_seq to state before mapping preview pixels to the full binned frame.", ara.MaskPreview)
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
	register("get_rotator_status", "Read rotator connection and motion state, with mechanical and sky angles in degrees.", func(ctx context.Context, id string) (jsontext.Value, ara.Result, error) {
		return client.GetDeviceStatusWithRequestID(ctx, ara.DeviceRotator, id)
	})
	register("get_preflight_checklist", "Read today's Ara readiness checks, warnings, UTC flip estimates and site-local unattended window. Start checks still apply.", client.PreflightChecklist)
	register("get_mount_verification", "Read plate-solve availability and camera choice without moving or syncing the mount.", client.MountVerification)
	register("get_end_night_status", "Read end-of-night steps and cancellation status.", client.EndNightStatus)
	register("get_autofocus_step_size", "Read next autofocus step size in focuser steps and its source.", client.AutofocusStepSize)
	register("get_bahtinov_state", "Read the mask focus loop status and frame dimensions in pixels.", client.BahtinovState)
	register("get_filter_offset_calibration", "Read pending filter focus offsets in focuser steps and per-filter results.", client.FilterOffsetState)
	register("get_liveview_stack", "Read liveview stacking counts and status.", client.LiveViewStackStatus)
	register("get_session_stack", "Read session stacking counts and status.", client.SessionStackStatus)
	register("get_guider_history", "Read up to 400 historical guide points with age in seconds.", client.GuiderHistory)
	register("get_guider_live", "Read live guider state and star position in frame pixels.", client.GuiderLive)
	register("get_guider_calibration", "Inspect guider calibration and measured steps.", client.GuiderCalibration)
	register("get_guiding_assistant", "Read assistant results without applying settings.", client.GuidingAssistant)
	register("get_polar_aligner", "Read motorized polar aligner presence, capabilities and position.", client.PolarAligner)
	register("get_saved_targets", "Read targets in the active profile with J2000 coordinates in degrees and UTC save times.", client.SavedTargets)
	register("get_sky_model", "Read the fitted sky model and UTC fit time when available.", client.SkyModel)
	register("get_tracking_calibration", "Read tracking exposure ceiling in seconds and UTC calibration time.", client.TrackingCalibration)
	register("get_tracking_prior", "Read prior unguided exposure in seconds and its source.", client.TrackingPrior)
	register("get_guider_settings", "Read the active profile advanced guider settings.", client.GuiderSettings)
	register("get_unguided_settings", "Read the active profile unguided imaging guard settings.", client.UnguidedSettings)
	register("get_session_statistics", "Read session and frame totals, integration hours and UTC image times.", client.SessionStats)
	register("get_solver_recommendation", "Calculate solver package recommendations for the current optics and field of view in degrees. Does not download anything.", client.SolverAdvice)
}
