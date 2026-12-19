# Tool reference

ara-mcp exposes the same MCP tools over stdio and Streamable HTTP. Ara remains the
source of truth for rig state, saved plans, operations, and sequence execution.
This reference describes the current implementation; live and hardware evidence is
bounded by the [compatibility notes](api-contracts.md#remaining-release-and-implementation-gates).

## Typical workflow

```mermaid
flowchart TD
    Read[Read server and rig context] --> Control{Need a change or action?}
    Control -- No --> Monitor[Read sequence, frame, job, or diagnostics]
    Control -- Yes --> Begin[begin_control]
    Begin --> Prepare[Validate and save plan, or request an allowed action]
    Prepare --> Observe[Read Ara state, job, or frame result]
    Observe --> End[end_control when finished]
```

The diagram is a usage guide, not an automatic sequence: authoring/saving and
starting are separate calls, and `begin_control` is required for mutations.

## Read and inspect

| Tool | Purpose |
| --- | --- |
| `get_server_context` | Ara identity, API versions, and server state. |
| `get_rig_context` | Active profile, site/imaging defaults, filters, and device status/capabilities. |
| `list_sequences`, `get_sequence` | List saved plans and read one plan. |
| `list_sequence_templates` | Read available templates and their bodies. |
| `validate_sequence` | Return Ara structural validation and the adapter's supported-palette result. This is not rig readiness or equipment preflight. |
| `get_sequence_state` | Read current Ara run state. A missing in-memory state does not prove completion. |
| `get_job_status` | Read an Ara background job. Job state is ephemeral and can disappear after Ara restarts. |
| `get_autofocus_state` | Read the current/recent autofocus run, including probes, fit, terminal result, and current frame sequence. |
| `get_autofocus_frame` | Return Ara's latest autofocus probe/confirmation JPEG as MCP image content, capped at 1 MiB; metadata includes Ara's `X-Frame-Seq`. |
| `get_autofocus_calibration` | Read stored Smart Focus calibration, or `calibrated: false` when Ara has none. |
| `list_faults`, `get_fault` | Browse retained fault history with bounded cursor pages/filters and read one fault. History may be pruned and is not a complete event journal. |
| `get_guide_focus_status`, `get_guide_focus_frame` | Read Ara's guide-camera focus lease status and the latest bounded JPEG frame when available. |
| `solve_frame` | Plate-solve a saved Ara frame; returns coordinates and solution metadata without exposing FITS data or server paths. |
| `list_frames`, `get_frame` | Browse saved frames and read frame metadata. |
| `get_frame_preview` | Return a bounded JPEG preview (maximum 1 MiB); Ara can return a placeholder if the FITS file is unavailable. |
| `get_recent_ara_events` | Read bounded events from the adapter-owned session socket, including exposure timing, guider measurements/session markers, autofocus probe/fit/results, equipment identity, state, progress, and fault/action context where Ara supplies it. Without control, no new events arrive; replay/overflow gaps are explicit. Reconcile with state tools. |
| `get_adapter_diagnostics` | Read Ara reachability and a local process/runtime sample. |

## Control, authoring, and execution

| Tool | Purpose |
| --- | --- |
| `begin_control` | Require an active Ara profile, claim the shared Ara session, and return a local `control_id`. |
| `end_control` | Release that session and invalidate its ID. It does not stop Ara work. |
| `create_sequence`, `update_sequence` | Save or edit a plan through Ara. Supply the required `control_id` and a new `intent_id`. |
| `instantiate_sequence_template` | Ask Ara to instantiate a template and save the resulting plan. |
| `start_sequence` | Re-read and preflight a saved plan, then request Ara to start it. |
| `stop_sequence_after_frame` | Ask Ara to file the current exposure and stop. Observe run state. |
| `pause_sequence`, `resume_sequence`, `stop_sequence`, `abort_sequence` | Request lifecycle actions against the expected current Ara run ID. |

The adapter accepts only its bounded supported sequence palette. Start checks Ara
validation, connected required devices, camera-reported exposure/gain/offset/binning
limits, and filter-wheel slots where used. These checks do not replace Ara's execution
guards. Read the full [sequence recipe](sequence-authoring.md) before authoring or
starting a plan.

Mutations use `control_id` and an `intent_id` to arbitrate/reconcile requests. Do not
automatically retry an uncertain equipment action. An accepted response is not
completion; read the relevant Ara sequence, job, frame, or device state. Run-control
tools require `expected_run_id`. Stop and abort use reserved interrupt capacity.

## Manual equipment actions

These tools are implemented and covered by fake-Ara/MCP contract tests. The full T07
set has not been exercised against a live daemon or physical equipment; only the
representative operations listed in T10 have simulator evidence.

| Tool | Equipment/action |
| --- | --- |
| `capture_exposure`, `abort_exposure`, `set_camera_cooler` | Camera exposure, exposure abort, and cooler setting. Exposures use seconds. |
| `slew_telescope`, `park_telescope`, `unpark_telescope`, `abort_telescope_slew` | Telescope motion and park actions. Coordinates use the units in the tool schema. |
| `move_focuser`, `run_autofocus`, `cancel_autofocus`, `recalibrate_autofocus` | Focuser movement; start/observe/cancel Ara autofocus; clear its stored calibration for the next successful Classic sweep. Cancellation can target a sequence-started run. Recalibration is refused during an active sequence or autofocus run. |
| `select_filter` | Select an available Ara-reported filter-wheel slot. |
| `start_guiding`, `stop_guiding`, `dither_guiding` | PHD2 guider actions; dither amplitude is in pixels. |
| `start_guide_focus`, `stop_guide_focus` | Start/stop Ara's guide-camera focus loop through its lease; status/frame reads are separate. |
| `center_on_coordinates`, `cancel_centering_job` | Start Ara's asynchronous coordinate-centering job or request cancellation of a queued/running centering job. The cancel tool returns an immediate Ara job-state observation; neither acceptance nor job cancellation proves the mount is stationary. |
| `emergency_stop` | Request Ara's synchronous best-effort emergency-stop ladder. Ara ec9c78a18 stops the mount in place and may turn off cooling. Check failed rungs. |

Autofocus cancel/recalibration and guide-camera focus start/stop require the current
control ID and a new intent ID. Recalibration is refused during an active sequence or
autofocus run. Centering returns an Ara job ID; use `get_job_status` to observe its
outcome. Mutations remain accepted requests until Ara state/job evidence confirms an
outcome.

Normal manual actions require active control, connected-device/capability checks,
and no active or paused sequence. Mount abort, exposure abort, and emergency stop
use the interrupt lane. Tool acceptance is not proof that hardware completed an
operation; use the returned frame/job identifier or read device state where available.

## Process dashboard (not an MCP tool)

When the optional diagnostics listener is enabled, it exposes local process health,
Prometheus metrics, and the self-updating resource dashboard at `/`. CSV/JSONL
exports and the optional bounded archive are described in the
[dashboard guide](resource-dashboard.md). Diagnostics access is separate from MCP
access; remote access requires separate credentials and TLS. Native pprof is
disabled by default and requires Basic authentication even on loopback.

### Checking completion

After a reconnect, check both `gap` and `stale` in `get_recent_ara_events`.
A fresh connection can still have missing history. If either flag is set,
use `get_sequence_state` and match the run ID before reporting progress.
An accepted resume can leave the run in `pausedawaitinguser`. Read the latest
`current_instruction_description` before deciding what to do, even if the
reason code is unchanged. See the [recovery checks](api-contracts.md#recovery-checks-on-merged-main-2026-12-19).

Inspect `reason_code` on `get_sequence_state` and recent events even when the
state says `completed`. In the [December simulator evidence](api-contracts.md#isolated-omnisim-run-2026-12-18), a camera disconnect produced
`instruction_failed` alongside `completed`. After reconnecting, read the run ID
and state again before explicitly claiming control or sending another command.

### Pausing a run on Ara ec9c78a18

A start and a run-specific interrupt cannot overlap. Read current run state
after a busy response. Emergency stop remains independent of starts.
Immediate pause cancels a pending deferred stop. Watch for paused or terminal
state after requesting a stop. Do not assume the run must reach stopped.
Immediate pause can discard an exposure and repeat it on resume. For an
exposure that should finish, use `pause_sequence` with `after_frame: true`
on the exact reviewed build. Flat sets and flips may finish first.
`stop_sequence_after_frame` defers stopping only during a running TakeExposure
step. A paused run or a run between exposures stops immediately. Supply control, intent,
sequence and expected run IDs. Check state after acceptance. Resume can
restart tracking and guiding or slew back after a flip, or remain held.

### Planning and live edits (Ara ec9c78a18)

| Tool | Behavior |
|---|---|
| `get_sequence_plan` | Read the queued plan by sequence UUID, including calibration blocks and progress. Coordinates are J2000 degrees. |
| `get_preflight_checklist` | Read today's equipment, storage, safety and alarm checks. Start still performs fresh checks. |
| `skip_sequence_target` | Skip the active target, Flats or Calibration block. This can interrupt the current frame and discard the rest of the block. Observe state after acceptance. |
| `update_sequence_run_fields` | Observe `paused`, then call `pause_sequence` with a fresh intent under this control to hold the run for editing. **Ara rewrites the entire saved sequence and can discard custom metadata.** Supply `confirm_rewrite=true` only after accepting this risk. Supply the saved modified_utc as base_modified_utc and 1–64 changes with child-index path, target, key and JSON value. Use target `item` with `ExposureTime` (seconds), `Gain`, `Offset`, `Binning` or `ImageType`. Other fields, conditions and triggers require offline editing. |

Both Ara and NINA `TakeExposure` items require `ErrorBehavior` 2 (AbortOnError).
Update older templates before saving or starting them. Use uppercase image types.
Ara checks for literal `LIGHT` before waiting for dome synchronization.
Ara ec9c78a18 migrates saved `DARKFLAT` to `DARK`. Live edits bypass this
migration and are refused for `DARKFLAT` because the shutter would open.

An automatic hold can resume without warning. The initial request to pause a running sequence does not establish edit permission. Confirm the hold with a new pause intent after Ara reports paused. After a resume attempt, use a fresh pause intent before editing again. Run edits require a paused state because Ara applies changes individually and a running exposure can observe a value before rollback. Edits require the exact ec9c78a18 build because older daemons can ignore
the revision. Use only X and Y for binning. Change filters and flat exposure ranges offline.
Camera edits must fit current exposure, gain, offset and binning limits. Live edits
cannot change loop counts, retry counts or error handling. An incomplete saved edit receipt leaves the result unknown.

The two mutations require control, intent, sequence and expected run IDs. Re-read
the saved plan after a conflict. If persistence fails the live tree may already
have changed. Reconcile before making another edit.

### Observing outcomes (Ara ec9c78a18)

Incomplete mount-limit reports create a gap. Read telescope state again.

For guiding start, stop and dither, pass the returned mutation.receipt_id as
`operation_id` to `get_recent_ara_events`. Check guider.ok and guider.error
on the matching guider.operation_complete event. Missing events, stale data
and replay gaps leave completion unknown. Check guider status separately.
A completed run with reason_code instruction_failed had failed steps.

### Ara equipment snapshots (ec9c78a18)

- `get_end_night_status` — Read End Night steps and cancellation status without control or arguments.
- `get_rotator_status` returns the connection state, runtime motion state and angles in degrees. An unavailable observation leaves motion unknown.
- `get_mount_verification` — Read plate-solve availability and camera choice without moving or syncing the mount.

### Additional rig commands (ec9c78a18)

All require control and a unique intent per logical action. HTTP 202 means
accepted. Check status before assuming that equipment has stopped.

- `verify_mount_position` — Take a plate solve and inspect `mutation.solve_outcome` on first dispatch or replay. Ara can restore trust on agreement. No implicit sync.
- `halt_focuser` — Interrupt focuser motion. Read get_rig_context to check focuser motion.
- `halt_rotator` — Interrupt rotator motion. Read get_rotator_status after acceptance.
- `cancel_end_night` — Supply `expected_run_id` from End Night status to request cancellation at the next step boundary. Accepted means cancellation is pending. Already completed actions stay in effect.
- `cancel_filter_swap` — Cancel the matching pending slot by `position`. This can fail a waiting sequence instruction.
- `end_night` — Finish an idle session. Choose leave (stop tracking in place), home or park. Ara stops guiding, disconnects devices and warms the cooler. Host shutdown and restart are disabled. Match `mutation.receipt_id` to `run_id` for progress and final steps via `get_end_night_status`.
  On verified Ara ec9c78a18 the adapter checks even after restart for an idle or terminal End Night state before allowing manual equipment actions or sequence starts. Stop and cancellation remain available.
- `confirm_installed_filter` — Report the zero-based position after the operator confirms installation. Requires operator_confirmed=true. Can move focus and release a waiting run.
- `set_tracking_rate` — Choose Sidereal, Lunar, Solar or King from advertised rates.
- `set_dome_follow` — Set enabled to control automatic dome movement. Following can be disabled while disconnected.

Both manual filter commands require a matching `runtime.pending_slot` from
`get_rig_context`. During a run, send `sequence_id` and `expected_run_id`.
Ara has no prompt ID, so recheck the slot and run after a delay.

`capture_exposure` also accepts image_type LIGHT, DARK, BIAS or FLAT.
Non-light types require the exact reviewed build because older servers may
silently take a light exposure. The default stays LIGHT.
- `get_autofocus_step_size` — Read next autofocus step size in focuser steps and its source.
- `get_bahtinov_state` — Read the mask focus loop status and frame dimensions in pixels.
- `stop_bahtinov_focus` — Stop the mask focus loop before removing the mask.
- `get_filter_offset_calibration` — Read pending filter focus offsets in focuser steps and per-filter results.
- `cancel_filter_offset_calibration` — Request cancellation of filter offset calibration. Observe status.
- `save_filter_offset_calibration` — Explicitly save finished offsets after reviewing measurements.
- `discard_filter_offset_calibration` — Discard pending measured offsets without saving them.
- `get_liveview_stack` — Read liveview stacking counts and status.
- `start_liveview_stack` — Start the liveview stack in Ara. Reset clears accumulated frames. Check stack status after acceptance.
- `reset_liveview_stack` — Reset the liveview stack in Ara. Reset clears accumulated frames. Check stack status after acceptance.
- `stop_liveview_stack` — Stop the liveview stack in Ara. Reset clears accumulated frames. Check stack status after acceptance.
- `get_session_stack` — Read session stacking counts and status.
- `start_session_stack` — Start the session stack in Ara. Reset clears accumulated frames. Check stack status after acceptance.
- `reset_session_stack` — Reset the session stack in Ara. Reset clears accumulated frames. Check stack status after acceptance.
- `stop_session_stack` — Stop the session stack in Ara. Reset clears accumulated frames. Check stack status after acceptance.

For mask focusing use `start_bahtinov_focus` with exposure_sec (0.05–30)
and binning (1–4). Read `get_bahtinov_frame` and use `pick_bahtinov_star`
with x and y in full binned pixels. Match the JPEG's `frame_seq` to
`get_bahtinov_state` before selecting a star. Scale preview coordinates to
the crop dimensions and add the crop origin. Without a crop, scale to
`frame_width` and `frame_height`. Stop the loop before removing the mask.
Stopping mask focus and cancelling offset calibration use the interrupt lane.
Pass `mutation.receipt_id` to `get_job_status` after starting offset calibration.
The same ID is available when replaying the intent.
`start_filter_offset_calibration` accepts 1–64 filter positions. Review the
job and per-filter status before saving. Save or discard terminal results
before starting another calibration. Both actions require `expected_job_id`
from `get_filter_offset_calibration` (`job_id`). Autofocus probes include asymmetry
when available.

`get_liveview_stack_frame` and `get_session_stack_frame` read Ara's respective
stack previews. All three JPEG tools return available=false before a frame
exists and cap a response at 1 MiB. Stack commands change processing only.
They can operate while a sequence runs. Reset clears accumulated frames.

### Guider, alignment, planning and diagnostic tools

- `get_guider_history` — Read up to 400 historical guide points with age in seconds.
- `get_guider_live` — Read live guider state and star position in frame pixels.
- `get_guider_calibration` — Inspect guider calibration and measured steps.
- `get_guiding_assistant` — Read assistant results without applying settings.
- `get_polar_aligner` — Read motorized polar aligner presence, capabilities and position.
- `stop_polar_correction` — Request a halt to motorized polar correction. Acceptance does not confirm a stop. A stop_not_confirmed cause means motion may continue.
- `resume_polar_correction` — Explicitly resume motorized polar correction. This can move both axes.
- `home_polar_aligner` — Move the polar aligner to its home position. Verify clearance first.
- `stop_polar_aligner` — Request a stop on both polar aligner axes. Check status after acceptance.
- `get_saved_targets` — Read targets in the active profile with J2000 coordinates in degrees and UTC save times.
- `get_sky_model` — Read the fitted sky model and UTC fit time when available.
- `get_tracking_calibration` — Read tracking exposure ceiling in seconds and UTC calibration time.
- `get_tracking_prior` — Read prior unguided exposure in seconds and its source.
  For `tracking_probe.rung_complete` events, check `tracking_probe.usable` before interpreting `passed`. False means insufficient measurement data. An omitted flag leaves usability unknown.
- `get_guider_settings` — Read the active profile advanced guider settings.
- `get_unguided_settings` — Read the active profile unguided imaging guard settings.
- `get_session_statistics` — Read session and frame totals, integration hours and UTC image times.
- `get_guider_residuals` returns up to 20 polar error estimates in arcminutes and drift in arcseconds per minute.
- `get_album_frames` requires an RFC3339 `since` timestamp. Narrow the interval on error. Ara has no page cursor here and results must fit both 500 rows and 512 KiB.
- `resolve_target` takes a `name` up to 128 bytes and returns J2000 degrees. Ara may send the name to SIMBAD on a local miss.
- `get_storage_contents` may scan the drive identified by `uuid`. It returns aggregate counts and the latest frame-file modification time in UTC. Only trust counts when readable is true. Missing counts on a readable drive produce an error.
- `get_equipment_identity` returns names and last-seen times by slot. Device identifiers are omitted.
- `get_solver_recommendation` asks Ara to calculate suitable packages for the optics without installing them.
