# Changelog

Notable changes are recorded here. Released versions will use Semantic Versioning
and dated headings. No release has been published.

## Unreleased
### Fixed

- Preserve emergency stop mount and cooler results, including explicit false values. Report legacy parking requests only when Ara supplies them.
- Report an unknown outcome without rung values when the synchronous stop report is missing or incomplete.
- Keep concurrent emergency-stop results unknown through replay while the first stop runs.


### Added
- Reject incomplete frame counts on readable drives.
- Surface unconfirmed polar stops and distinguish verified total error from fine error in arcminutes.
- Add guider diagnostics, polar aligner control, target and profile lookups, solver advice, session statistics and bounded album and storage reads.
- Preserve tracking probe usability separately from the pass result.
- Match mask previews to their frame sequence and protect pending filter offsets with job IDs.
- Add mask focusing, filter offset calibration, probe asymmetry and Ara live view and session stacks.
- Allow focus stops during busy commands and preserve the filter calibration job ID on replay.

- Bind End Night cancellation to its run ID and preserve mount solve outcomes on replay.
- Block conflicting manual commands and starts while an adapter-dispatched End Night is active.
- Preserve End Night run IDs on replay and reject manual DARKFLAT exposures because Ara opens the shutter.
- Add controlled mount verification, end-of-night routines, filter confirmations, frame types, equipment halts, tracking rates and dome following.
- Expose rotator motion and angles separately from halt acceptance.
- Verify pending manual swaps and active run IDs. Recheck control after capability reads.

- Surface run failure reasons, flip and mount holds, and match guider completion events by operation ID.
- Mark incomplete mount-limit evidence as an event gap instead of inventing stop results.

- Require an explicit operator pause and consent for Ara’s full sequence rewrite, validate edited trees and resolve repeated saved filters.
- Read sequence plans and daily checklists, skip targets and edit live sequence settings with revision checks.
- Check live camera edits against connected equipment and preserve the run failure policy.
- Limit live changes to the five verified exposure settings. Other Ara settings can change execution limits without validation.
- Require AbortOnError for NINA and Ara exposures and refuse live DARKFLAT edits.
- Validate live frame types and require offline filter edits to prevent silent slot fallback.
- Keep loop counts and retry counts fixed during live edits.
- Require verified Ara revision support for live edits. Reject ambiguous binning and changes to flat exposure ranges.

- Send bodyless POSTs with explicit zero length so Ara accepts immediate pause.
- Respect Ara WebSocket capacity delays, surface bounded refusals and block unverified mount moves. Add deferred pause and stop controls.
- Reject overlapping starts and run-targeted stops so a replacement run cannot receive an earlier stop.


- Restyle the optional resource dashboard with an astronomy-inspired, responsive
  theme, accessible CPU/RSS gauges, and live SVG trend charts over the latest 60
  samples. CPU is normalized to one logical core; the RSS gauge is relative to its
  visible history peak, not total system memory.
- Add a newest-first dashboard table for the latest 50 Ara WebSocket events from the
  adapter's existing owned-session buffer. Rows include event time/type, device
  type/ID/name, state, removal, and bounded fault/action/progress context where present.
  Preserve and render Ara exposure lifecycle timing, guider step/session telemetry, and
  autofocus probe/fit/result details without retaining raw payloads or image bytes. The
  dashboard stream reports stale/gapped sessions and never opens a second Ara WebSocket.
- Add autofocus run/state/frame/calibration tools, controlled cancellation and
  recalibration; bounded retained Ara fault-history readers; guide-camera focus
  lifecycle/status/frame tools through Ara's existing lease; and saved-frame solve plus
  controlled coordinate-centering/job tools. Async acceptance remains distinct from
  observed completion; live evidence is limited to the simulator exposure event path.
- End-user install and connection guide with local stdio and beside-Ara Streamable
  HTTP MCP examples, deployment diagrams, and a concise tool reference. Document the
  `v0.1.0` first-version plan and provide a source-build and cross-platform archive/
  SHA-256 checksum procedure with license and exact-source links. No release is
  published; non-RPi4 runtime and Ara compatibility limits remain explicit.
- Initial T12 live resource monitoring on the optional diagnostics listener: bounded
  shared sampler history, a self-updating page/SSE feed, and finite filtered CSV/JSONL
  downloads, with retained/exported range metadata and explicit unavailable/truncated
  range behavior. Add validated Viper limits and bounded export-duration/outcome and
  subscriber/stream metrics, plus locally served Datastar JS v0.21.4 patch updates.
  Add opt-in bounded rotating JSONL history and streaming archive exports. Remote
  Basic-auth/TLS Chromium access and initial RPi4 resource measurements are recorded
  in T10; trusted-certificate/reverse-proxy, full-disk failure, Pi 3-class, and physical
  imaging-workload validation remain open.
- T10 non-root systemd deployment example with persistent archive storage, graceful
  restart and rollback guidance, and systemd credential loading for direct diagnostics
  TLS. Add opt-in native pprof routes on the diagnostics listener, requiring Basic-auth
  credentials even for loopback access. Live RPi4/OmniSim save/read/run/manual-camera
  flows passed through both Streamable HTTP and a local stdio process.
- T07 manual equipment tools for camera exposures/cooler, telescope slew/park/unpark/
  abort, focuser move/autofocus, filter selection, PHD2 guiding start/stop/dither,
  and Ara's emergency-stop ladder.
  Actions share T04 control/arbitration, refresh run/device/capability state, reserve
  interrupt capacity for stop actions, and return acceptance separately from frame,
  job, and immediate device observations.
- T08 job and frame readers (`get_job_status`, `list_frames`, `get_frame`), Ara JPEG
  thumbnails returned as MCP image content with a 1 MiB response bound, and a bounded
  event history on the adapter-owned Ara WebSocket. Event replay/retention gaps are
  explicit and reconciled by current-state REST tools; no unbound WebSocket is opened.
- T09 Streamable HTTP MCP endpoint at `/mcp` using the shared tool server, SDK
  bearer authentication, Origin protection, TLS for non-loopback binds, structured
  Chi request logging/recovery, HTTP metrics/traces, bounded requests, and graceful
  service shutdown. Recovered faults after HTTP headers are committed are counted as
  failures without appending a second MCP/SSE response. Concurrent session isolation
  is verified with the official SDK v1.8.0 client; no named third-party host or target-
  board compatibility claim is made.
- T06 sequence execution tools: `get_sequence_state`, `start_sequence`,
  `pause_sequence`, `resume_sequence`, `stop_sequence`, and `abort_sequence`.
  Start checks the saved plan, Ara validation, palette, selected profile, connected
  devices, live camera limits, and filter slots; authoring/start reject
  `ContinueOnError` plans.
  Run-control checks `expected_run_id`, stop/abort use the reserved lane, and accepted
  commands remain distinct from observed state. Ara's profile-library selection is
  used when its server-state placeholder is null. The lifecycle was exercised on the
  pinned RPi4 OmniSim setup; current-master/release compatibility remains gated by O1.
- T05 sequence-authoring tools for template listing/instantiation, `validate_sequence`,
  saved-plan create/update through T04 arbitration, opaque body preservation, and a
  bounded executable-palette check. Ara validation is structural, not rig preflight.
- T04 `begin_control`/`end_control` stdio tools with an active-profile prerequisite,
  adapter-owned Ara session WebSocket, heartbeat replies, takeover rejection,
  same-session reconnect, restart/expiry invalidation, and best-effort session release
  on shutdown. Add bounded intent receipts, normal and reserved-interrupt dispatch
  lanes, run-state preflight checks, and control/connection metrics. Sequence-execution
  and equipment-action tools remain unavailable until their owner tasks wire into the
  dispatcher.
- Optional Chi diagnostics HTTP listener with liveness/readiness/status probes,
  Prometheus exposition, structured access/recovery logging, and loopback-default
  Basic-auth/TLS access policy.
- Runnable Cobra/Viper CLI and official MCP Go SDK v1.8.0 stdio server with read-only
  Ara context/sequence tools, structured tool signals, and paced process diagnostics.
- Resty-backed Ara HTTP gateway with bounded request/response handling, explicit
  accepted/unknown mutation outcomes, GET-only retries, and OpenTelemetry signals.
- Go 1.27.x module and initial project documentation.
- Tool-neutral agent instructions and development workflows under `.agents/`.
- Commit-pinned JetBrains modern Go and samber Go skills, with upstream licenses
  and a skills lock file.
- GitHub CI, dependency updates, and issue and pull request templates.
- Agent instruction index, development guide, and a task-by-task implementation
  plan with dependencies, deliverables, and acceptance criteria.
- Logging and observability requirements, with feature-level instrumentation and
  verification responsibilities in the implementation plan.
- Task-based routing for the full bundled skill catalog, Cobra/Viper application
  choices, safety/generics and `lo`/`mo` guidance, and red-green-refactor requirements.
- Chi v5/middleware/render HTTP stack requirements, with structured request/recovery
  logging and streaming-aware implementation and verification criteria.
- Raspberry Pi 3/4/5-class small-SBC deployment intent, bounded resource requirements,
  and CPU/memory/headroom validation tasks.
- Process resource sampling, self-hosted SSE dashboard, and CSV/JSONL statistic-export
  requirements, with bounded history and a dedicated T12 implementation task.
- Plan-review resolutions: cooperative UI/MCP control, command arbitration/replay/
  completion contracts, preflight/context, degraded recovery, access, Datastar,
  provisional resource budgets, and optional bounded postmortem JSONL archival.
- Early T13 diagnostics HTTP foundation and revised dependencies so the dashboard/
  exports and platform/integration checks do not wait for all equipment features.
- Owner-assigned outstanding upstream, client/version, and measurement verification.
