# ara-mcp implementation plan

**Status:** T00–T18 are complete. T08 used a live daemon with simulated equipment.
T11 release preparation is complete. This plan tracks delivery
status and acceptance evidence;
it is not itself an implemented capability list. The planned first adapter version is
`v0.1.0`; no tag or release is published.

## Table of contents

- [Goal and scope](#goal-and-scope)
- [Cross-cutting requirements](#cross-cutting-requirements)
- [Resolved policies and outstanding verification](#resolved-policies-and-outstanding-verification)
- [Task list](#task-list)
- [Task details](#task-details)
  - [T00 — Repository foundation](#t00-repository-foundation)
  - [T01 — Ara compatibility and tool contracts](#t01-ara-compatibility-and-tool-contracts)
  - [T02 — Ara HTTP client](#t02-ara-http-client)
  - [T03 — Executable, stdio, and read-only tools](#t03-executable-stdio-and-read-only-tools)
  - [T13 — Basic diagnostics HTTP foundation](#t13-basic-diagnostics-http-foundation)
  - [T04 — Ara control ownership and connection lifecycle](#t04-ara-control-ownership-and-connection-lifecycle)
  - [T05 — Sequence authoring](#t05-sequence-authoring)
  - [T06 — Sequence execution](#t06-sequence-execution)
  - [T07 — Manual equipment tools](#t07-manual-equipment-tools)
  - [T08 — Progress, events, and image previews](#t08-progress-events-and-image-previews)
  - [T09 — Streamable HTTP deployment](#t09-streamable-http-deployment)
  - [T12 — Resource dashboard and exports](#t12-resource-dashboard-and-exports)
  - [T10 — Deployment and end-to-end validation](#t10-deployment-and-end-to-end-validation)
  - [T11 — First release preparation](#t11-first-release-preparation)
  - [T14 — Rich Ara event context](#t14-rich-ara-event-context)
  - [T15 — Autofocus lifecycle tools](#t15-autofocus-lifecycle-tools)
  - [T16 — Ara fault history](#t16-ara-fault-history)
  - [T17 — Guide-camera focus](#t17-guide-camera-focus)
  - [T18 — Plate solving and centering](#t18-plate-solving-and-centering)
- [Outstanding verification](#outstanding-verification)
- [Completion and maintenance](#completion-and-maintenance)

## Goal and scope

Deliver one Go 1.27.x MCP adapter using the official MCP Go SDK, with shared tools
for two modes: agent-launched local stdio and a persistent Streamable HTTP service
beside Ara server. Ara remains the authority for equipment and imaging sessions.
Intended telescope-side targets include Raspberry Pi 3/4/5-class Linux ARM64 SBCs
with limited CPU/RAM. Co-located deployment leaves headroom for the imaging stack;
adapter targets do not override Ara's independent hardware requirements.

The first release should let an agent inspect a rig, prepare and save a sequence,
let the user review it in Ara, start and monitor it through the agreed control
handoff, and request a focused set of manual actions. Disconnecting the agent or
adapter must leave Ara's accepted work under Ara's control.
Assume that while MCP controls the rig, the user will not send UI mutations and
one adapter is its controller. This cooperative workflow removes the need for a
new UI/REST ownership-lock feature.
The application also monitors its own resources on a self-hosted, self-updating
SSE dashboard and provides CSV/JSONL downloads from bounded retained statistics.

Start with Ara's existing structured sequence format and templates. Natural-language
interpretation belongs to the AI agent; this adapter does not need an embedded
LLM or a second planning/execution engine. Add specialized sequence builders only
when real authoring experience shows that raw JSON or templates are insufficient.

The [architecture notes](architecture.md) own the call flow, route inventory,
upstream evidence, and known limitations. The [development guide](development.md)
owns check commands. This plan owns delivery order and task acceptance criteria.

## Cross-cutting requirements

All runtime implementation tasks use
[test-driven red-green-refactor](development.md#test-driven-development), one
observable behavior at a time. Task work includes its RED/GREEN evidence and retained
regression tests. Assess and load applicable skills before work, including testing
and observability skills for their respective behavior. There is no later task that
retrofits all tests or instrumentation after feature implementation.

[Logging and observability requirements](observability.md) apply to every runtime
task. Implement structured logs, bounded metrics, correlated traces, and relevant
health/diagnostic behavior alongside each feature. Exporting telemetry is
configurable; instrumentation and its tests are part of acceptance in both modes.

T02 owns upstream request measurements. T03 establishes the process logger, tool
instrumentation, shared resource sampler, and read-only adapter diagnostics.
T13 delivers basic Chi diagnostics serving independently of equipment tools.
T04/T08 add connection and event signals. T09 adds full HTTP MCP transport;
T12 delivers the self-hosted resource page,
dashboard SSE, bounded history, and CSV/JSONL exports per
[resource-dashboard.md](resource-dashboard.md). T10 supplies profile access and
deployment/resource evidence. T05–T07 preserve correlation and distinguish saved-plan
changes, accepted commands, and observed results.

[Small-SBC resource constraints](architecture.md#deployment-targets-and-resource-constraints)
also apply to every runtime task: bound work, retained state, payload/preview sizes,
and telemetry; reuse connections; pace polling/reconnects; and test backpressure
and cleanup. T03 records an initial footprint, T08 checks event/preview growth,
and T10 validates target-board budgets and shared-service headroom.

## Resolved policies and outstanding verification

[first-release-policy.md](first-release-policy.md) is the canonical resolution of
the plan review: cooperative control, explicit control phases, command arbitration/
interrupts, bounded intent receipts, operation-specific tracking, preflight/context,
degraded/restart behavior, access, Datastar, history/archive, and provisional budgets.
Implement its contracts rather than re-opening those choices implicitly in each task.

The [outstanding table](first-release-policy.md#outstanding-verification) assigns
baseline/client compatibility, operation evidence/palette, restart fields, Datastar
version pairing, and board measurements to owner tasks. These require implementation
or integration evidence; documentation alone cannot complete them. Read-only WS
enhancement is optional because the first-release REST fallback covers monitoring.

## Task list

Status is recorded here once; the detailed sections explain the work. `Complete`
requires implemented deliverables and recorded verification, not merely a design.

| ID | Task | Status | Depends on |
| --- | --- | --- | --- |
| T00 | [Repository foundation](#t00-repository-foundation) | Complete | — |
| T01 | [Ara compatibility and tool contracts](#t01-ara-compatibility-and-tool-contracts) | Complete for master `6374eede`; first Ara release remains gated by O1; no named MCP host is claimed | T00 |
| T02 | [Ara HTTP client](#t02-ara-http-client) | Complete — merged in [PR #2](https://github.com/cavenine/ara-mcp/pull/2), commit `14c30de`; `go test -race -shuffle=on -count=1 ./...`, `go vet ./...`, `go build ./...`, `go mod tidy -diff`, `go mod verify`, formatting, and diff checks passed | T01 |
| T03 | [Executable, stdio, and read-only tools](#t03-executable-stdio-and-read-only-tools) | Complete — process-level stdio smoke, five read-only tools, typed configuration, metrics/traces, and paced process diagnostics; repository checks and five platform cross-builds passed. Completion evidence below. | T02 |
| T13 | [Basic diagnostics HTTP foundation](#t13-basic-diagnostics-http-foundation) | Complete — Chi diagnostics listener, access policy, probes/status/metrics, and middleware behavior verified. | T03 |
| T04 | [Ara control ownership and connection lifecycle](#t04-ara-control-ownership-and-connection-lifecycle) | Complete — cooperative session tools, arbitration core, reconnect/restart invalidation, lifecycle signals, and local plus Ara-daemon verification are recorded below; O2 global run discovery remains an explicit upstream limit | T03 |
| T05 | [Sequence authoring](#t05-sequence-authoring) | Complete — authoring tools, adapter palette check, template/create/update round trips, conflict handling, recipe, and pinned LRGB evidence are recorded below | T04 |
| T06 | [Sequence execution](#t06-sequence-execution) | Complete — live Ara/OmniSim lifecycle and device preflight verified on the RPi4 build; current-master/release compatibility remains under O1 | T05 |
| T07 | [Manual equipment tools](#t07-manual-equipment-tools) | Complete — Ara client/tool contracts, capability/run preflight, interrupt lane, fake-Ara/MCP tests, and repository checks passed; no live-device claim | T04, T06 |
| T08 | [Progress, events, and image previews](#t08-progress-events-and-image-previews) | Complete — contract tests and live Ara/OmniSim recovery checks passed | T06, T07 |
| T09 | [Streamable HTTP deployment](#t09-streamable-http-deployment) | Complete — authenticated SDK transport, committed-header fault accounting, and independent concurrent sessions verified with SDK v1.8.0; no named third-party host or target-board claim | T03, T04, T13 |
| T12 | [Resource dashboard and exports](#t12-resource-dashboard-and-exports) | Complete — bounded sampler/history, local Datastar page/SSE, live/archive CSV/JSONL exports, CPU/RSS charts, and a newest-first Ara event table with bounded equipment identity and event context; no extra WebSocket is opened. Config limits, range/gap reporting, and browser behavior are verified; T10 records RPi4 load and remote TLS checks. | T03, T13, T08 |
| T10 | [Deployment and end-to-end validation](#t10-deployment-and-end-to-end-validation) | Complete for the measured RPi4/OmniSim deployment: systemd, live stdio/HTTP, active-run recovery, pprof, remote TLS browser, and bounded resource stress verified. Pi 3/physical/trusted-CA claims are excluded; O5 records remaining resource limits. | T05–T09, T12, T13 |
| T11 | [First release preparation](#t11-first-release-preparation) | Complete — end-user install/configuration guide, tool reference, source/build/archive/checksum procedure, and license/source notice index added. `v0.1.0` is the planned first version; no release tag/artifacts published. Claims remain bounded to recorded Ara/OmniSim and CI evidence. | T10 |
| T14 | [Rich Ara event context](#t14-rich-ara-event-context) | Complete — bounded exposure, guider, and autofocus projections flow through MCP snapshots and dashboard rows; malformed/oversized contexts mark gaps, reconnect/replay remains sequenced, and only the owned WebSocket is used. Source-reviewed against Ara `29f72ea2246a1343a60724361d271912610b3503`; focused and repository checks recorded below. | T04, T08, T12 |
| T15 | [Autofocus lifecycle tools](#t15-autofocus-lifecycle-tools) | Complete — bounded run/calibration readers, 1 MiB JPEG frame as MCP image with Ara frame sequence, owned-control cancel/recalibrate actions, active-run checks, and state reconciliation. | T04, T07, T08, T14 |
| T16 | [Ara fault history](#t16-ara-fault-history) | Complete — read-only bounded cursor pages/filters and fault detail, with validated numeric cursor, page limits, and token filters; no control required. | T02, T03 |
| T17 | [Guide-camera focus](#t17-guide-camera-focus) | Complete — owned-control start/stop through Ara's guider lease, preflight for connected guider/polar alignment/runs, plus status and bounded JPEG frame readers/observations. | T04, T07, T08, T14 |
| T18 | [Plate solving and centering](#t18-plate-solving-and-centering) | Complete — saved-frame solve, finite UUID/coordinate validation, telescope/run preflight, asynchronous center jobs and controlled job cancellation with status reconciliation. | T04, T06, T08, T14 |

First milestone: T01–T03, a real read-only stdio adapter. T13/T12 can then deliver
local HTTP diagnostics/dashboard/downloads before all equipment tools are complete.
T04–T06 add sequence control; T09 HTTP MCP can land once control and the HTTP
foundation exist. T07/T08 complete manual actions/monitoring; T10/T11 validate and
release the combined product. Existing task IDs remain stable. The T14–T18 follow-on
Ara API work was delivered in priority order: richer owned-session events, autofocus
lifecycle, durable fault history, guide-camera focus, then plate solving/centering.

## Task details

### T00 Repository foundation

**Deliverables:** public `cavenine/ara-mcp` repository, local checkout, Go module,
AGPL license, contribution templates, CI, project docs, and generic `.agents/`
guidance with commit-pinned public Go skills and preserved licenses.

**Acceptance:** setup checks pass with Go 1.27.x; the README distinguishes setup
from implemented features; project files are reviewed and committed.
No runtime or hardware validation is claimed.

### T01 Ara compatibility and tool contracts

**Goal:** establish exactly which Ara behavior the first tools can rely on.

**Work:**

- Recheck the Ara commit/version referenced in `architecture.md` and select the
  baseline to test against. Inspect backing services as well as endpoints and DTOs.
- Define the initial tool names, argument/result schemas, units, and expected errors.
  Map each to an upstream route; identify reads, saved-plan mutations, and rig actions.
- Include acceptance/correlation identity, completion/failure authority, cancellation,
  retry classification, intent/run-ID semantics, and receipt-only limitations per tool.
  Verify actual Ara behavior, including completed-run retries and missing state.
- Select a released official MCP Go SDK version and supported protocol versions.
- Define the Cobra command surface, Viper keys/precedence and environment bindings,
  and startup validation/output contracts. Pin released versions with T03 implementation.
- Define the Chi HTTP endpoint/middleware contract and diagnostic render payloads,
  including structured logging hooks and SDK stream-preservation requirements for T09.
- Apply the resolved provisional payload/concurrency/retention/footprint defaults
  from `first-release-policy.md`; verify feasibility instead of leaving limits unset.
- Define resource sample fields/units and supported-platform availability, sampling
  cadence/history bounds, and dashboard/export access contracts. Datastar/Go SDK,
  CPU denominator, and initial history/archive/access policies are selected; verify
  field/API/version pairing rather than choose another framework implicitly.
- Capture small, sanitized request/response fixtures from the verified contracts.
- Resolve the control/authoring policy questions needed by T04–T06. Record an
  upstream gap rather than exposing an option whose implementation is missing.
- Verify packaged template deserialization/execution subset, `get_rig_context` inputs,
  sequence-list run-state visibility and cursor-pagination behavior, restart/session
  invalidation, and emergency-stop results.
  Record target/filter metadata and event-catalog gaps, and keep unsupported guarantees
  fail-closed. Maintain O1–O3/O6 with source, test, and simulator evidence.

**Deliverables:** current-master compatibility notes, initial tool contract table,
and sanitized fixtures to drive T02 tests. Source and OmniSim evidence are recorded
in [api-contracts.md](api-contracts.md); Ara-specific release-tag checks wait for
Ara's first release, while full route/client tests continue with T03/T04/T07/T09.
Keep the architecture document as the overview.

**Acceptance:** every planned first tool has an evidenced request/result contract.
Unused start options, limited validation, and any required Ara changes are named.
No runtime dependency is chosen merely because a bundled skill recommends it.

### T02 Ara HTTP client

**Goal:** implement one reliable upstream client used by all tool handlers.

**Work:**

- Add a focused private Ara client and Resty-backed HTTP gateway with configured base
  URL, shared client, deadlines, context propagation, and bounded response reads.
- Validate configuration and route parameters. Decode Ara's wire format and
  problem responses, preserving useful upstream error context without credentials.
- Support required pagination and represent synchronous, accepted, and failed
  outcomes distinctly. Handle empty successful bodies correctly.
- Preserve opaque sequence bodies and upstream identifiers. Implement mutation
  idempotency/reconciliation only for the routes whose support T01 verifies.
- Separate GET retry/recovery from mutation dispatch; implement structured unknown/
  receipt-only outcomes and the per-operation tracking table without universal-job assumptions.
- Test request formation, status/body handling, malformed JSON, deadlines, and
  lost mutation responses using `httptest`.
- Instrument normalized request outcomes/latency and child spans; verify sanitized
  error context and request correlation without duplicate lower-layer error logs.

**Deliverables:** Ara client and focused HTTP contract tests, with no MCP-specific
transport logic in this package.

**Acceptance:** tests prove the observed upstream contract and uncertain outcomes
are not retried blindly or reported as completed. Default checks need no Ara server.
Request metrics and trace tests include decoding failures and deadlines.

### T03 Executable, stdio, and read-only tools

**Goal:** ship the first usable slice: an agent reading real Ara state over stdio.

**Work:**

- Add `cmd/ara-mcp/`, pin the official MCP SDK plus Cobra/Viper, and register a small
  shared tool set with typed generic SDK tool handlers.
  Keep executable wiring thin and implementation private.
- Implement Cobra commands/flags and Viper configuration for transport/Ara URL,
  help/version behavior, and supported diagnostics settings. Resolve explicit flags
  > environment > optional file > defaults into a validated typed configuration.
  Use isolated command/config instances, stderr diagnostics, signals, and bounded shutdown.
- Establish JSON `slog` records, configurable levels, tool metrics/spans, and a
  read-only adapter diagnostic tool per `observability.md`. External exporters
  remain optional and diagnostic listeners remain off unless configured.
- Introduce one paced process/runtime sampler for CPU, RSS/Go memory, goroutines,
  uptime, and available process statistics. Share it with diagnostics/metrics and
  test rate calculations, unavailable/warmup values, lifecycle, and low-cost collection.
- Start with server/equipment state and sequence list/detail tools. Validate schemas
  and map Ara errors to MCP tool errors with structured results.
- Add read-only `get_rig_context` for the selected profile/site/imaging/filter context
  and connected identities/capabilities. Initially require a rig set up in Ara's UI.
- Start local diagnostics/sampling with valid configuration even when Ara is offline.
  Keep mutations unregistered until their API/build contracts are reviewed; ensure
  unknown/incompatible server versions remain inspectable through safe read tools.
- Add early platform cross-build checks and available native tests when executable/
  OS-specific code lands, rather than first discovering portability problems in T10.
- Test discovery and calls with the SDK's in-memory transport; add a process-level
  stdio smoke check that detects stray stdout logging.
- Add real build/run commands and one local-agent configuration example to the
  development guide.
- Record a release-build startup/idle and representative read-only footprint to
  establish the CPU/memory baseline before additional runtime features.

**Deliverables:** runnable stdio adapter, read-only tools, and working agent example.

**Acceptance:** an MCP client lists and calls the tools against a test Ara endpoint;
invalid arguments produce useful errors; stdout contains protocol frames only.
No control-slot claim is needed merely to inspect Ara.
Tests verify log level/redaction, request correlation, logical tool outcomes,
balanced in-flight gauges, and trace operation with export disabled.
RED/GREEN command tests prove precedence, false/zero values, missing/invalid config,
test isolation, useful help without an Ara connection, and no usage/banner pollution
of MCP stdout while serving.
Tests cover degraded startup/local monitoring, unknown-baseline read-only behavior,
and the first real-Ara simulator integration recipe in addition to mock/SDK-in-memory
checks. Mutating tools remain absent until their owner tasks complete.

**Completion evidence (2026-10-05):** focused RED/GREEN slices added the MCP server
(`go test -count=1 ./internal/mcpserver`, initially missing `New`/`Options`, then
unknown `list_sequences`/diagnostics tools), CLI/config (`go test -count=1 ./internal/app`,
initially missing `LoadConfig`/`NewCommand`), and sampler (`go test -count=1
./internal/monitor`, initially missing `NewSampler`). Each focused package passed
after implementation. Retained coverage includes config precedence/zero values,
MCP SDK discovery/calls, error sanitization, admission bounds, metrics/traces,
process CPU warmup/rate/pacing, offline Ara diagnostics, and real-executable stdio
framing. Final checks passed: `gofmt -l .`, `go mod tidy -diff`, `go mod verify`,
`go vet ./...`, `go test -race -shuffle=on -count=1 ./...`, `go build ./...`,
`git diff --check`, and cross-builds for Linux amd64/arm64, Darwin amd64/arm64,
and Windows amd64. The docs check covered 18 documents, 331 local links/anchors,
14 task sections with acyclic dependencies, and all 47 bundled skill routes.
The opt-in live-Ara simulator recipe is documented but was not run through the new
MCP process; no named host or physical-rig compatibility is claimed. A stripped
Linux/amd64 local baseline is recorded in [development.md](development.md#small-sbc-validation).

### T13 Basic diagnostics HTTP foundation

**Goal:** make the application's local diagnostics useful without waiting for full
equipment control or HTTP MCP transport.

**Work:**

- Pin Chi v5/render and build the optional diagnostics listener, health/readiness/
  status/metrics routes, structured middleware logging, and shared request correlation.
- Implement loopback defaults and the selected separate Basic-auth/TLS remote access
  policy. Protect profiling when later enabled; invalid access configuration fails startup.
- Expose shared T03 sample/diagnostic data even while Ara is unavailable. Preserve
  proper liveness/degraded readiness and zero equipment/attention side effects.
- Establish streaming-safe wrappers/route policies for T12's SSE and T09's later SDK
  mount, with RED/GREEN router, denial/recovery, and cancellation checks.

**Deliverables:** diagnostics HTTP/router/access foundation, configuration/examples,
health/status/metrics, and integration tests. No equipment tool dependency is needed.

**Acceptance:** a stdio process can enable local HTTP diagnostics without polluting
stdout; valid configuration starts them while Ara is down. Probes/readers make no
mutations, structured logs/access work, and stream-capable response writers survive
the middleware chain. T12 and T09 extend this tested foundation.

**Completion evidence (2026-10-05):** `go test -count=1 -run
'^TestLoadConfigDiagnosticsAccess$' ./internal/app` failed first for a remote
listener without authentication/TLS and passed after configuration validation was
added. Router tests cover Basic-auth denial/allow, trusted request IDs, live/degraded
readiness, status, Prometheus exposition, sanitized recovery logging, and flushing
through Chi's request logger. A further RED/GREEN test showed `/readyz` and `/status`
each made an upstream request (three for three probes), then verified one shared
cached Ara health check for repeated probes. Final repository checks: `gofmt -l .`,
`go mod tidy -diff`, `go mod verify`, `go vet ./...`,
`go test -race -shuffle=on -count=1 ./...`, `go build ./...`, and cross-builds for
Linux amd64/arm64, Darwin amd64/arm64, and Windows amd64. No live Ara diagnostics
listener was tested; hardware/network deployment validation remains T10 work.

### T04 Ara control ownership and connection lifecycle

**Goal:** implement the cooperative control phase and command arbitration before
introducing mutations, assuming no human UI writes during MCP control.

**Work:**

- Implement explicit begin/end control with a fresh local control ID, existing Ara
  handoff/session handling, and the configured-rig prerequisite. Saved-plan mutations
  and normal equipment/run actions require control; ending it does not stop a run.
- Implement the selected policy using Ara's connect/session/handoff contract and
  the session-bound WebSocket behavior required for holder liveness.
- Keep MCP connections separate from the single adapter identity. Trusted HTTP
  agents share authority but normal dispatch remains serialized; test collisions,
  active-run manual-action rejection, reserved interrupts, intent replay/conflicts,
  receipt-capacity behavior, and expected-run-ID checks.
- Handle denial, another controller, session expiry, reconnect, and shutdown.
  Do not silently exploit legacy REST access or continually signal human attention.
- Use only valid adapter-owned WS sessions. On expiry/restart, invalidate control
  and use read-only REST polling; require new explicit begin control. Never reconnect
  unbound, auto-reclaim a slot, release stale queued mutations, or auto-resume/start.
- Re-read identity/version/resume epoch and authoritative run/job state on recovery.
  Exercise server restart separately from network reconnect and preserve unknown/
  interrupted outcomes when evidence is lost.
- Expose connection/control state and confirmed heartbeat freshness; log loss and
  recovery without emitting a record for every heartbeat or changing user-attention rules.

**Deliverables:** documented ownership policy, the necessary connection/event
handling, and lifecycle tests.

**Acceptance:** a simulated human owner can retain control; a rejected handoff
cannot still result in a mutating request. Recovery and adapter shutdown leave
accepted Ara work intact, and connections/goroutines terminate cleanly.
No UI lock/server REST enforcement is claimed. Actual Ara integration verifies that
read-only monitoring/reconnects do not signal attention via unbound WS, that control
IDs expire correctly, and that overload cannot prevent supported stop/abort dispatch.
Connection metrics and diagnostic state distinguish denied ownership, a broken
WebSocket, and a healthy read-only adapter.

**Completion evidence (2026-10-05):** stdio `begin_control`/`end_control` require an
active Ara profile, preserve a private session capability, bind only the owned
session WebSocket, send the current resume cursor, answer heartbeat pings, reject
takeover requests, and release the slot on end/shutdown without stopping an Ara run.
Recovery checks server UUID/version/build, profile, `/server/session` liveness, resume
cursor, and the bounded sequence page; it reclaims only the same still-live session.
Expiry, rejection, profile change, or daemon restart invalidates the local ID and
requires another explicit begin. Session and run-state reconciliation are read-only;
no sequence or equipment mutation tool is added in T04.

The mutation dispatcher requires the active `control_id`, serializes the normal lane,
retains a separate reserved-interrupt lane, requires fresh Ara preflight for
manual/start/run-control actions, and checks `expected_run_id`. Its SHA-256 intent
ledger is bounded to 1,024 intents/1 MiB, stores no request/result bodies, replays
matching outcome metadata, rejects argument conflicts, and rejects normal overflow.
At capacity, stop/abort-class interrupts remain dispatchable without a receipt. Ara
O2 provides no complete global active-run scan; callers must fail closed when their
fresh evidence cannot establish the required run scope. No cross-client REST
ownership or global one-run guarantee is claimed; T05–T07 must route mutation tools
through this dispatcher.

Focused RED/GREEN covered `TestConnectWithRequestIDClaimsAraControlSession`,
`TestDisconnectWithRequestIDReleasesAraControlSession`,
`TestOpenControlWebSocketBindsSessionAndNegotiatesProtocol`,
`TestResumeControlWebSocketSendsLastSeenCursor`,
`TestMaintainControlWebSocketAnswersAraHeartbeatAndRejectsTakeover`,
`TestControlManager_BeginRequiresConfiguredProfile`,
`TestControlManager_DispatchMutationReplaysIntentAndRejectsArgumentConflict`,
`TestControlManager_DispatchMutationSeparatesInterruptLaneAndGuardsRunState`, and
`TestControlManager_DispatchChecksAraIdentityBeforeMutation`. Each was run red for
the missing behavior, then passed after implementation. Additional green tests cover
capacity overflow with interrupt availability, ambiguous claim handling, reconnect
with the same ID, restart/expiry invalidation without re-claim, shutdown cleanup,
diagnostic state, tool discovery/calls, metrics, trace linkage, and session-secret
redaction. Full checks passed: formatting, module tidy/verification, vet, shuffled
race tests, build, and Linux amd64/arm64, Darwin amd64/arm64, and Windows amd64
cross-builds.

Live Ara check (2026-10-05): through an SSH tunnel to the RPi4 daemon at
`34b59e6de1d5ab0d5afe51ddb6a4206e935e3f4c` (Ara 1.0.0.0, .NET 10.0.12, Debian 13
arm64), the integration test claimed and released a free session, bound WS protocol 1,
resumed cursor `0`, received/responded to the daemon heartbeat, reclaimed the same
session ID after a socket reconnect, and rejected a competing claim. The manager's
active-profile check denied begin because this daemon had no active profile; the
session remained disconnected afterward. No equipment endpoints or physical-device
commands were used. Exact tagged test commands are recorded in `development.md`.

Live profile-selection check (2026-10-05): on the same RPi4 Ara build, the profile
library reported an active profile while `/server/state.current_profile_id` remained
null. `TestLiveAraBeginControlUsesProfileRepositorySelection` passed through the SSH
tunnel using `/profiles.active_id`; it acquired and released the Ara control session
without issuing equipment commands.

### T05 Sequence authoring

**Status:** Complete (2026-10-05). Added template list/instantiation, structural
validation, saved-plan create/update, and a pinned executable-palette check. Opaque
JSON bodies are forwarded without re-marshaling through generic maps. Every saved-plan
mutation requires T04 control/intent IDs and uses its dispatcher; template
instantiation is not treated as idempotent. Tool descriptions and the recipe
separate structural validation from the start-time rig preflight still owned by T06.

**Goal:** let an agent prepare a saved plan without starting equipment actions.

**Work:**

- Add create/update and validate tools, plus template listing/instantiation.
  Reuse list/detail tools from T03 for inspection and review.
- Accept the verified structured sequence body and preserve its `$type` tree,
  schema version, identifiers, conditions, triggers, and unknown data on round-trip.
- Preserve metadata but reject unsupported executable types/parameters against the
  verified palette; only supported bounded recipes/loops can be considered executable.
  T06 performs fresh rig, required-slot, filter-capability, and equipment preflight
  before start. Ara's limited `/validate` remains an additional structural check.
- Exercise at least one real executable imaging template/body from the targeted
  Ara version; do not assume every advertised template is executable.
- Interpret validation's `valid`/`reason` result, not just HTTP 200. State the
  upstream check's limits and surface invalid or unsupported plans honestly.
- Provide an authoring recipe: inspect equipment/profile context, select a template
  or construct a body, validate, save, and read back for review in Ara.

**Deliverables:** sequence-authoring tools, verified example body/template,
round-trip tests, and an agent-facing recipe.

**Acceptance:** a plan can be saved and read back unchanged without calling start
or any equipment endpoint. Active-run update conflicts and invalid bodies return
useful errors. The recipe works with the ownership policy selected in T04.
Saved-plan mutation diagnostics contain correlation/sequence IDs, not sequence bodies.

**Completion evidence (2026-10-05):** MCP tool/`httptest` contract tests cover template
listing with opaque bodies, validation reason handling and palette distinction,
create with exact raw JSON plus Ara idempotency key and same-intent replay/read-back,
update PATCH-only fields and Ara active-run conflict, template instantiation without
an upstream idempotency claim, and rejection of unknown executable types before
dispatch. RED/GREEN was recorded for the missing template, create, update, and
instantiation tools and for unsupported-type dispatch. The focused tests are
`TestListSequenceTemplatesPreservesOpaqueBodies`,
`TestValidateSequencePreservesOpaqueBody`,
`TestValidateSequenceDistinguishesStructuralValidityFromUnsupportedPalette`,
`TestCreateSequenceSavesOpaqueBodyWithIntentKey`,
`TestCreateSequenceRejectsUnsupportedExecutableTypeBeforeSaving`,
`TestUpdateSequenceSendsOnlyRequestedPatchFields`,
`TestUpdateSequenceReportsAraActiveRunConflict`,
`TestUpdateSequenceRejectsUnsupportedBodyBeforePatch`,
`TestInstantiateSequenceTemplateSavesWithoutStarting`,
`TestSupportedSequencePaletteAcceptsBoundedLRGBBlock`, and
`TestSavedSequenceLogCorrelatesIDWithoutBody`. Fake Ara handlers fail unexpected
routes, so these tool paths cannot silently start a run or hit equipment endpoints.
The agent-facing steps and limits are in [`sequence-authoring.md`](sequence-authoring.md).

The verified example is Ara's `lrgb-dso` packaged template at commit
`6374eede73383851486e6fb498a3311a3be58d82`. Its bounded
`SequentialContainer`/`LoopCondition`/`SwitchFilter`/`TakeExposure` body ran on the
pinned Ara development daemon with OmniSim in the T01 check: four reduced one-loop
filter blocks saved four simulated frames. Ara's target/filter attribution and
reported frame count disagreed with the frame catalog; authoring does not mask or
resolve those O3 execution/reporting limits. Exact live observations are in
[`api-contracts.md`](api-contracts.md#sequence-event-restart-and-emergency-stop-checks-2026-10-0405).

Final checks passed: `gofmt -l .`, `go mod tidy -diff`, `go mod verify`, `go vet ./...`,
`go test -race -shuffle=on -count=1 ./...`, `go build ./...`, `git diff --check`, and
cross-builds for Linux amd64/arm64, Darwin amd64/arm64, and Windows amd64.

### T06 Sequence execution

**Status:** Complete (2026-10-05) for the tested Ara RPi4 development build. The
current-master/release compatibility gate remains O1; no physical-rig claim is made.

RPi4 test setup (2026-10-05): Ara `1.0.0.0`, commit
`34b59e6de1d5ab0d5afe51ddb6a4206e935e3f4c`, Debian 13 ARM64; OmniSim `v0.4.0`,
commit `012a5778b4335b17332b9bffd8f3a0c561c727d8`, pinned artifact SHA-256
`a39950f525075d6aaaa40ec2c13bc8dcc765a0acfbd728799cce1a2addef9bc9`. The enabled
`ara-mcp-omnisim.service` binds only to `127.0.0.1:32323`; Ara's existing
AlpacaBridge listener on port 6800 was left unchanged. The active profile
`ara-mcp-t06-omnisim` (`e1d64755-e2ae-46f1-aa43-c6e67419e1e9`) connects only the
OmniSim camera and filter wheel, labels the six simulated filter slots, and writes
captures under `/tmp/ara-mcp-t06-captures`. Ara reports the camera connected with
800×600 capability, 0.001–3,600 second exposure range, gain/offset 0, and 1–4
binning. The profile's six labels match the simulated wheel slots. This setup was
used for the live execution check below; no telescope device was connected or moved.

**Initial RED/GREEN evidence (2026-10-05):** the Ara execution-route contract test
first failed to compile because the state/start/pause/resume/stop/abort client methods
were absent, then passed after they were added. `TestGetSequenceStateReturnsAraObservation`
and `TestStartSequencePreflightsAndReturnsAcceptedState` first failed with unknown
MCP tools, then passed after registration. `TestStartSequenceReturnsUnknownWithoutRetryingAmbiguousResponse`
first showed an ambiguous 500 as an unstructured tool error; it now returns a structured
`unknown` receipt and state observation, and intent replay does not issue another start.
Other retained contracts cover disconnected-camera/active-run/filter-slot/camera-limit
preflight, `ContinueOnError` rejection, fresh expected-run-ID checks, the reserved
stop/abort lane, cancellation after acceptance, and terminal-observation deduplication.
The live RPi4 check first exposed Ara returning 415 for a bodyless resume; ara-mcp now
sends the verified safe body `{\"recenter\":false,\"refocus\":false}`.

Live T06 command:
`ARA_MCP_LIVE_ARA_URL=http://127.0.0.1:15556 go test -tags=integration -count=1 -v -run '^TestLiveAraSequenceStartAndStateWithPinnedOmniSim$' ./internal/mcpserver`.
It passed: a saved 0.1-second simulated light exposure reached `completed`; a second
looped run reached `paused`, resumed, stopped, restarted, and aborted. The test deletes
its saved sequences and releases control. No telescope motion or physical equipment
was used. Final checks passed: `gofmt -l .`, `go mod tidy -diff`, `go mod verify`,
`go vet ./...`, `go test -race -shuffle=on -count=1 ./...`,
`env -u ARA_MCP_LIVE_ARA_URL go test -tags=integration ./...`, `go build ./...`, and
`git diff --check`.

**Goal:** control the lifecycle of a saved sequence while Ara owns execution.

**Work:**

- Add explicit start, pause, resume, stop, abort, and run-state tools. Distinguish
  stop/abort semantics based on verified Ara behavior.
- Use sequence/run identifiers and return accepted results for asynchronous commands.
  Observe the authoritative state rather than assuming a requested transition occurred.
- Apply the control/intent/expected-run-ID rules, one-run policy, and per-tool status
  table. Test retries after terminal completion, lost responses, stale run-control,
  adapter/Ara restart, and unavailable correlation with structured unknown results.
- Expose recenter/refocus resume options only as supported by the chosen Ara baseline.
- Define behavior for repeated calls, missing sequences, existing runs, command
  timeouts, and cancellation after an operation has been accepted.
- Keep start separate from create/validate. Do not offer a hardware-free execution
  mode based on Ara's currently unused `DryRun` field.

**Deliverables:** execution tools and lifecycle/error tests against controlled Ara
responses, plus an end-to-end save/start/status recipe.

**Acceptance:** acceptance and completion are distinguishable; pause reports the
observed state; duplicate starts and uncertain responses do not create uncontrolled
replays. Agent disconnect does not trigger stop/abort.
Logs, counters, and traces keep acceptance, observed terminal results, and uncertain
mutation outcomes distinct; a returned tool-call span does not remain open all night.

### T07 Manual equipment tools

Stop report validation passed the missing, partial and already-running MCP cases in
`TestEmergencyStopRequiresRungReport` after the empty-response case failed.

Emergency stop (#23) implemented against Ara ec9c78a18. Hardware-free emergency stop and replay tests
verify partial failure, explicit false and absent fields across current and legacy
responses. Live confirmation remains with T08.

**Status:** Complete for the pinned Ara master source contract. Implemented camera,
telescope, focuser, filter-wheel, guider, and emergency-stop actions through Ara's
client and T04 dispatcher. Job/frame result readers remain T08; no live daemon or
physical-device validation is claimed.

**Goal:** expose a focused set of manual actions through Ara, sharing its guards.

**Work:**

- Start with camera exposure/abort/cooling, mount slew/park/unpark, focuser move/
  autofocus, filter selection, and guider start/stop/dither where the API supports them.
- Define individual tool contracts with explicit units and capability requirements.
  Use existing device status to explain disconnected or unsupported operations.
- Route every action through the same Ara client and ownership policy. Preserve
  upstream busy/state errors when a sequence or another operation owns equipment.
- Reject conflicting manual mutations during active/paused runs; implement the
  verified mount-abort/emergency-stop interrupt tools outside normal saturation.
  Receipt-only device actions report accepted/observed state without invented causal completion.
- Return job identifiers for job-backed operations and accepted results where the
  upstream action completes asynchronously.
- Test important state conflicts and input boundaries with fake upstream responses.

**Deliverables:** the selected manual-action tools, API mappings, and behavior tests.

**Acceptance:** no direct AlpacaBridge route or arbitrary HTTP passthrough exists.
Units, capability errors, and sequence conflicts are visible to the agent; acceptance
is never presented as evidence that the mount/exposure/autofocus has finished.
Tool/upstream diagnostics correlate each action and represent capability/state
conflicts separately from adapter faults.

**Completion evidence:** `go test -count=1 -run '^TestStartExposureUsesAraContract$'
./internal/ara` first failed to compile because the Ara exposure request/response
method was missing, then passed after the route client was added. `go test -count=1
-run '^TestCaptureExposureUsesAraAndReturnsAcceptance$' ./internal/mcpserver` first
failed with unknown MCP tool, then passed after registration and verifies accepted
outcome plus Ara's frame ID. `go test -count=1 -run
'^TestDitherGuiderUsesAraPixelQuery$' ./internal/ara` first failed to compile due to
the missing guider client method, then passed with `pixels` on Ara's verified query
route. Retained focused tests cover all selected Ara POST routes, disabled
cooler setpoint omission, camera bounds, active-run rejection, disconnected-device
and unsupported-cooler reporting, guider operation receipts, and emergency-stop rung
results/replay without redispatch.

Final checks passed: `gofmt -l .`, `go mod tidy -diff`, `go mod verify`,
`go vet ./...`, `go test -race -shuffle=on -count=1 ./...`, `go build ./...`,
`git diff --check`, and cross-builds for Linux amd64/arm64, Darwin amd64/arm64,
and Windows amd64. No live Ara T07 action or physical device was exercised. Ara
source/behavior compatibility remains bounded to pinned master commit
`6374eede73383851486e6fb498a3311a3be58d82`; release and physical-rig verification
remain outstanding under O1/T10.

### T04–T07 compatibility (#24–27)

TestTargetedStopBlocksReplacementStart reproduced a start during session
verification and passed after interlocking starts with targeted interrupts.

TestCapacityRecovery detected a premature reconnect with the delay removed
and passed with a one-second Retry-After inside the recovery window.

The pause, stop and abort framing test failed with chunked empty requests and
passed with explicit zero-length POSTs in TestSequenceExecutionRequests.

Hardware-free tests against Ara ec9c78a18 contracts cover frame controls,
mount trust, 4xx refusals and capacity backoff. The trusted-mount refusal is covered in the December T08 check.
Successful solve verification still needs a suitable rig.

### T06 planning follow-up (#29, #30)

TestUnsafeRunEdit reproduced invalid camera and error policy writes. TestEditFields
reproduced incomplete saved results. Both passed with preflight and receipt checks.

Implemented read-only planning and guarded run changes for Ara ec9c78a18.
Mock MCP checks cover a saved plan, checklist, asynchronous target skip and
refusal while running and paused-run edits with 200, 409, 422 and uncertain persistence failure.

### T08 Progress, events, and image previews

**2026-12-19 completion (#50, #51).** The [recovery checks](api-contracts.md#recovery-checks-on-merged-main-2026-12-19)
covered unexpected tracking loss, a refused flip that stayed paused after
acceptance, duplicate terminal replay, cursor expiry, REST reconciliation and
control expiry on Ara ec9c78a18 with OmniSim v0.4.0. These are simulator results.

**2026-12-18 follow-up (#40).** See the [December simulator evidence](api-contracts.md#isolated-omnisim-run-2026-12-18) for the
ec9c78a18 daemon, isolated setup, actual frame counts, stop results, refusal,
terminal failure and process restart. An unexpected tracking or flip hold remained
open at that point. The accepted-but-paused case, concurrent halts, cancellation and read limits
passed against fake Ara with Go 1.27 vet, shuffled race tests and build.

**Implementation status (2026-10-05):** added Ara job status and cursor-paged frame
list/detail readers, 1 MiB-bounded JPEG thumbnails as MCP image content, and a
128-event/1 MiB shared buffer fed only by T04's adapter-owned WebSocket. Events are
deduplicated by sequence, reconnect resumes from the last observed sequence, expired
resume/buffer gaps are explicit, and diagnostics expose event freshness/backlog/drop
state. Outside owned control, readers use REST and no monitoring socket is opened.
Ara endpoint/service evidence is pinned to
[`6374eede`](https://github.com/open-astro/openastro-ara/tree/6374eede73383851486e6fb498a3311a3be58d82).

RED/GREEN evidence: `TestGetJobStatusUsesAraContract` and
`TestFramePreviewReturnsBoundedImageBytes` first failed to compile because the client
methods were absent; each passed after its client method was added.
`TestFrameListRejectsUnboundedPageParameters` first failed because the Ara boundary
returned an unclassified argument error; it now reports `RequestError` with the
bounded `invalid_request` class.
`TestMaintainControlWebSocketDeliversAraEvents` and
`TestMaintainControlWebSocketReportsExpiredResumeAsGap` first failed because the event
type/reader entry point was absent; both pass with the retained event support.
`TestFramePreviewReturnsMCPImageContent` first failed because progress-tool
registration did not exist, then passed with an SDK client receiving JPEG
`ImageContent`; it also verifies `get_job_status`. Additional tests cover frame
pagination/detail routes, 1 MiB preview bounds, and event count/dedup/overflow bounds.
Focused GREEN commands: `go test -count=1 -run
'^(TestGetJobStatusUsesAraContract|TestFramePreviewReturnsBoundedImageBytes|TestFrameThumbnailRejectsResponseAboveOneMiB|TestFrameCatalogUsesAraCursorAndDetailRoutes|TestFrameListRejectsUnboundedPageParameters|TestMaintainControlWebSocketDeliversAraEvents|TestMaintainControlWebSocketReportsExpiredResumeAsGap)$'
./internal/ara` and `go test -count=1 -run
'^(TestFramePreviewReturnsMCPImageContent|TestControlManagerRetainsBoundedDeduplicatedAraEvents|TestGetServerContext)$'
./internal/mcpserver`. The live T08 event-resume/REST fallback flow had not yet been run
against an Ara daemon; Ara job state remains ephemeral and lost event history requires
the caller to reconcile through current-state REST readers.
Final repository checks passed: `gofmt -l .`, `go mod tidy -diff`, `go mod verify`,
`go vet ./...`, `go test -race -shuffle=on -count=1 ./...`, `go build ./...`, and
`git diff --check`; cross-builds passed for Linux amd64/arm64, Darwin amd64/arm64,
and Windows amd64. No target-board resource or live Ara T08 claim was made in October.

**Goal:** let the agent inspect long-running work and captured results.

**Work:**

- Add job status and the frame list/detail/preview operations needed by the recipes.
  Return supported MCP image content with bounded payloads instead of embedding FITS files.
- Extend the T04 WebSocket connection to observe relevant sequence, equipment,
  job, and failure events. Follow Ara's version/heartbeat/resume contract.
- Outside a valid owned control session, use the shared read-only REST fallback.
  Do not create unbound subscriptions just to monitor; test their attention-free
  behavior against actual Ara and preserve explicit stale/unknown observations.
- Keep state queries useful without push-event support from the agent client.
  Use current Ara state after reconnect and distinguish stale observations.
- Expose MCP progress/resources only where SDK and client support make them useful;
  status tools remain the baseline. Do not build a local durable job database.
- Test event recovery, connection shutdown, failed jobs, missing previews, and
  response-size limits.
- Instrument event processing/freshness, reconnects, and any queues/dropped events.
  Deduplicate replayed terminal observations and keep identifiers out of metric labels.
- Bound preview bytes and per-consumer event/state retention; exercise slow clients
  and reconnects without unbounded memory growth or busy polling.

**Deliverables:** status/result tools, event integration, and monitoring examples.

**Acceptance:** an agent can identify pending, running, completed, and failed work,
retrieve a preview when available, and recover after an event gap without inventing
state or leaking background connections.
Heartbeat freshness is distinct from ordinary event activity; idle rigs do not
generate false outage reports or info-level frame/heartbeat noise.

### T09 Streamable HTTP deployment

**Implementation evidence (2026-10-05):** the app serves the shared MCP server at
`/mcp` over the official SDK Streamable HTTP handler. Bearer authentication uses
the SDK auth middleware; same-origin/explicit trusted-Origin checks use Go's
`CrossOriginProtection`, and SDK localhost Host protection remains on. HTTP uses
the T13 Chi request-ID/logging/recovery stack with request metrics and spans,
2 MiB body bounds, cancellation propagation, optional configured TLS, and graceful
shutdown. `TestHandlerServesSDKProtocolWithBearerAuthAndOriginProtection` uses a real
SDK HTTP client to initialize, open SSE, list tools, close a session, then verifies
Origin denial, local request-ID replacement, HTTP request metrics, in-flight balance,
and spans. `TestHandlerRejectsMissingBearerToken` verifies requests do not reach MCP;
`TestConfigRequiresAuthenticatedHTTPListener` verifies required bearer access and
TLS for non-loopback binds. `TestClosingOneHTTPClientLeavesOtherSessionUsable` proves
closing one of two authenticated SDK sessions leaves the other usable. SDK v1.8.0
does not expose session accounting/admission; the first-release four-session limit is
conditional on that SDK support, so no custom counter is added. The SDK v1.8.0 client
is the supported compatibility baseline; no named third-party host or target-board
deployment is claimed.

The new RED test initially failed to compile because the handler-composition seam
did not exist (`undefined: composeHandler`). After extracting that seam and wiring
recovery fault state into HTTP metrics, `go test -count=1 -run
'^TestHandlerRecordsCommittedPanicAsTransportFault$' ./internal/httpmcp` passed. The
full composed-handler/auth/SSE checks passed with
`go test -count=1 -run 'TestHandler(RecordsCommittedPanicAsTransportFault|ServesSDKProtocolWithBearerAuthAndOriginProtection|RejectsMissingBearerToken)$' ./internal/httpmcp`.
Final checks passed: `go test -race -shuffle=on -count=1 ./...`,
`env -u ARA_MCP_LIVE_ARA_URL go test -tags=integration ./...`, `go vet ./...`,
`go build ./...`, `go mod tidy -diff`, `go mod verify`,
`go test -count=1 -run '^TestClosingOneHTTPClientLeavesOtherSessionUsable$' ./internal/httpmcp`,
and `git diff --check`.

**Goal:** serve the same adapter as a persistent MCP endpoint beside Ara.

**Work:**

- Extend T13's Chi foundation with the MCP listener, reusing its structured logging/
  access/streaming conventions and pinned Chi/render dependencies.
- Mount the official SDK's Streamable HTTP handler at the documented endpoint,
  preserving protocol methods/headers and JSON/SSE framing. Use the same MCP tool
  registration and handlers as stdio; render ordinary diagnostic payloads with typed
  Chi render responses, without re-encoding SDK messages or native metric/profile data.
- Compose Chi request-ID middleware, correlation/tracing, request logging/metrics,
  recovery, and access checks in the tested order. Bridge `RequestLogger`'s formatter
  hook to the shared JSON `slog` logger and recovery entry. Discard untrusted IDs,
  normalize routes, redact attributes, and emit one final request/fault summary.
- Implement selected bearer-auth/TLS MCP access with SDK primitives, configured
  Origin/Host behavior, and real supported-client examples. Diagnostics credentials
  are separate/read-only; all authenticated MCP agents share the operator authority.
- Apply the T04 control identity policy across concurrent MCP clients. An MCP session
  must not silently become an independent equipment controller.
- Handle HTTP disconnects, request cancellation, and service shutdown without
  changing accepted Ara operations.
- Preserve writer flushing and streaming through middleware. Scope short-route
  deadlines/content-type/compression policies appropriately; no blanket timeout
  or write deadline may kill a valid MCP stream or trigger a mutation retry.
- Add a remote-agent example and transport-parity/access tests.
- Instrument HTTP requests and enable configurable diagnostic `/healthz`, `/readyz`,
  and metrics serving on the separate loopback-default diagnostics listener.
  Test the access model and exporter failure/flush bounds.

**Deliverables:** Chi-based HTTP mode, render-backed diagnostic payloads, structured
middleware logs/metrics, documented access/configuration model, and parity tests.

**Acceptance:** both modes expose the same tool contracts and upstream behavior.
Network-facing control is configured with the selected access model; unauthorized
requests do not reach Ara. One client's disconnect does not break another's reads.
Diagnostic probes/scrapes never claim Ara control or perform mutations, and HTTP
protocol success is not counted as tool success when the tool result is an error.
RED/GREEN tests through the complete router prove middleware order, request ID
handling, 404/405/auth/fault diagnostics, render status/content type, and SDK SSE
flush/disconnect behavior beyond ordinary-route deadlines. Recovery after committed
headers produces a structured fault without appending a second error payload or
rewriting committed headers; the SDK client observes stream termination/failure.

### T12 Resource dashboard and exports

**Status:** Complete for the T12 implementation deliverables (2026-10-06). Bounded live
and optional archive history, the locally served Datastar dashboard/SSE, and filtered
live/archive CSV/JSONL downloads are implemented and covered by tests/browser smoke.
No target-board or remote-deployment performance claim is made; T10/O4/O5 retain that
external validation.

The latest T12 slice reports retained/exported instance, range, and sample counts in
export response headers. An entirely expired/future range returns 416 before file
attachment headers; an overlapping request that predates retention is served with an
explicit truncation header. Export duration/outcome, active exports, current
subscribers, subscriber-limit rejections, and stream outcomes are now instrumented.
Viper now resolves and validates sample interval, history count/age, dashboard
subscriber limit, export concurrency, and optional archive directory; the validated
defaults are 2s, 1,800 samples/1h, four subscribers, and two exports. The local
Datastar/browser pair is JS v0.21.4 and Go SDK v1.2.2, served with the bundle's MIT
license and smoke-tested in Chromium. The Go SDK SSE writer emits the stable v0.21
`datastar-merge-fragments` event using its generic event method.

The optional archive uses four 8 MiB JSONL segments, a 64-sample queue, bounded
five-second flushes, tail-record repair at restart, and streamed fixed-size archive
snapshots. Archive output is selectable via `source=archive`; malformed complete rows
are skipped and sample-sequence gaps are counted by `X-Resource-Archive-Gap-Count`,
while a partial trailing record is repaired on startup. Live Datastar SSE IDs pair
the process instance and sample sequence; clients reconnect at the latest state and
the page flags restarts or skipped/coalesced sample sequences.

Manual browser smoke (2026-10-06): Chromium with configured Basic Authorization loaded
the diagnostics page, observed Datastar sample patches, and reported no console errors.
Requests stayed on the local page, pinned JS bundle, and same-origin SSE stream. Archive
CSV/JSONL both returned 200 with attachment/range headers; all 52 JSONL rows parsed.
This validated loopback Basic auth, not remote/TLS browser behavior. Target-board
overhead remains unmeasured.

**Focused RED/GREEN evidence:**

- `go test -count=1 -run '^TestResourceExportsUseSharedSampleHistory$' ./internal/diagnostics` first returned 404 for both export routes, then passed after the endpoints were added.
- `go test -count=1 -run '^TestSamplerRetainsBoundedOrderedHistory$' ./internal/monitor` first failed to compile because `Sampler.History` did not exist, then passed after history/identity support was implemented.
- `go test -count=1 -run '^TestSamplerSubscriptionsCoalesceLatestAndRespectLimit$' ./internal/monitor` first failed to compile because bounded sample subscriptions were absent, then passed after adding coalescing subscriptions.
- `TestResourceStreamSendsCurrentSampleAndFlushes` verifies a sample over the composed Chi middleware and Datastar SDK SSE writer.
- `TestResourceExportReportsAndRejectsUnavailableRetainedRange` first returned HTTP 200 with an empty attachment for a wholly expired interval; it now returns 416 with retained-range metadata, and identifies partial truncation.
- `TestResourceExportsRecordMetricsAndBalanceActiveCount` first failed to compile because diagnostics had no meter dependency; it now verifies export outcomes/duration and a balanced active-export counter.
- `TestLoadConfigEnvironmentFileAndDefaults` first failed to compile because resource settings were absent from the typed config; it now verifies environment values/defaults, while `TestLoadConfigRejectsInvalidResourceLimits` rejects an explicit zero interval and `TestResourceSampleFlagOverridesEnvironment` verifies flag precedence.
- `TestSamplerConfigBoundsHistoryAndSubscribers` verifies configured history retention and subscriber limits.
- `TestHandlerServesPinnedDatastarRuntimeLocally` and `TestResourceStreamSendsCurrentSampleAndFlushes` first failed with a missing static asset/custom `resource` event; they now verify the pinned local runtime and its `datastar-merge-fragments` patch wire format.
- `TestArchivePersistsAndRotatesWithinQuota` first failed to compile because the archive writer was absent; it now verifies rotation, retained segment limits, and restart append. `TestArchiveRecoversPartialTailAfterRestart` verifies recovery from an interrupted trailing row. `TestArchiveExportsStreamRetainedJSONLAndCSV` checks both archive formats and surfaced corruption gaps.
- `TestArchiveQueueDropsWithoutBlockingWhenWriterIsBusy` verifies bounded nonblocking queue overflow. `TestServeHTTPStartsAndShutsDown` verifies an enabled archive flushes a sample before shutdown.
- `TestSamplerContinuesAfterArchiveWriteFailure` injects a closed archive file and verifies subsequent process samples still advance.
- `TestResourceStreamSendsCurrentSampleAndFlushes` first failed because the SSE patch had no resumption ID; it now verifies `instance_id:sample_sequence`. `TestResourceStreamMarksReplayedGap` verifies a stale cursor produces an explicit reconciliation message.

Resource-bound configuration uses Viper flags/environment/file/default precedence:
sample interval 250ms–1m, at most 1,800 retained fixed-size samples/1h, 1–4
subscribers, and 1–2 concurrent exports. The defaults match the first-release policy.

Latest checks passed: `gofmt -l .`, `go test -race -shuffle=on -count=1 ./...`,
`go vet ./...`, `go build ./...`, `go mod tidy -diff`, `go mod verify`,
`env -u ARA_MCP_LIVE_ARA_URL go test -tags=integration ./...`, and
`git diff --check`; docs validation checked 18 documents and 340 local links/anchors.
Cross-builds passed for Linux amd64/arm64, Darwin amd64/arm64, and Windows amd64.

**Goal:** monitor the application's own resources through a self-hosted live page
and downloadable CSV/JSONL statistics, within the small-SBC budget.

**Work:**

- Use T03's shared sampler and T13's listener; add byte/count/age-bounded history with explicit
  retained range/instance metadata. Select the measured cadence/limits with Viper
  configuration and typed validation.
- Serve read-only HTML and pinned local Datastar assets/Go SDK on the diagnostics
  listener. Verify the frontend/SDK version pairing and licensing. No runtime CDN,
  Node, or external collector is required.
- Implement dedicated dashboard SSE for initial/current state and ongoing updates,
  with reconnect/freshness indicators and bounded subscriber lifecycle/backpressure.
  Keep it separate from Ara WebSocket and MCP SSE/protocol messages.
- Add finite CSV and JSONL download endpoints with stable schema/units, proper
  attachment headers, validated range filters, and bounded consistent snapshots.
  Stream rows without locking/stalling the sampler; handle unavailable values,
  empty history, evicted ranges, and cancellation explicitly.
- Add the opt-in bounded rotating JSONL archive and retained archive export path for
  postmortem samples. Test restart, rotation/quota, write failure, full disk/queue,
  bounded flushing, explicit gaps, and sampling/control continuing after archive failure.
- Apply diagnostics access policy to page/feed/downloads. Use browser-compatible
  remote auth without URL credentials, and retain structured middleware logging.
- Use RED/GREEN tests from `resource-dashboard.md`, plus a browser smoke check for
  automatic updates, offline/local assets, readable units, freshness, and downloads.

**Deliverables:** shared retained resource data, a self-hosted live dashboard,
CSV/JSONL downloads, configuration/access docs, and behavior/browser checks.

**Acceptance:** the application reports its own CPU, memory, live goroutine and
related usage with honest units/availability/freshness. The page self-updates;
both downloadable formats parse and match the retained ordered sample snapshot.
Multiple/slow viewers or exports do not multiply collectors, stall sampling,
grow unbounded buffers, or change Ara state. Stdio remains protocol-only.
All [dashboard acceptance criteria](resource-dashboard.md#acceptance-criteria) hold;
T10 measures the feature's sustained resource cost on the intended SBC target.

### T10 Deployment and end-to-end validation

**Status:** Complete for the measured RPi4/OmniSim deployment. Added [`deployment.md`](deployment.md) and a non-root
[`ara-mcp.service`](ara-mcp.service) example with loopback defaults, persistent bounded
archive storage, journal logging, graceful shutdown, update, rollback, and systemd
credential-based direct TLS instructions. The unit was installed and exercised on the
RPi4, then left enabled/running with MCP and diagnostics listeners restored to loopback.
The live simulator flows and remote Basic-auth/TLS dashboard browser path passed, as did
protected native profiling and the exact 1 MiB MCP image-preview test on Linux/ARM64.
Pi 3, physical imaging, and trusted-CA/reverse-proxy support are explicitly unvalidated
and not claimed. The at-limit dashboard CPU stress exceeded its provisional 5% busy
target; that O5 limitation is recorded and must be considered before broader resource
claims.

**Software checks (2026-10-06):** `go test -race -shuffle=on -count=1 ./...`,
`env -u ARA_MCP_LIVE_ARA_URL go test -tags=integration ./...`, `go vet ./...`,
`go build ./...`, `go mod tidy -diff`, and `go mod verify` passed on Linux/amd64 in the
uncommitted T10 working tree based on `main` commit `7674e04`; cross-builds passed for
Linux amd64/arm64, Darwin amd64/arm64, and Windows amd64. A live
`systemd-analyze verify /etc/systemd/system/ara-mcp.service`
passed on the Pi; the deployed unit ran as `DynamicUser=yes` with its persistent archive
and journal output. The checked-in `TestLiveAraSequenceStartAndStateWithPinnedOmniSim`
passed over both the official SDK Streamable HTTP client and a local stdio process. It
saved/read a plan, verified a missing-plan tool error, completed a short run, exercised
pause/resume/stop/abort, and accepted one simulated camera exposure; `get_frame_preview`
returned a 291-byte JPEG (possibly Ara's placeholder), not a maximum-size preview. Its
stdio run also
closed the adapter during a 1,000-iteration simulated run, restarted a fresh process,
began a new control phase, and confirmed Ara still reported the same active run ID before
continuing. Cleanup released Ara control and removed saved test sequences.
With `ARA_MCP_LIVE_SYSTEMD_RESTART_HOST` set, the HTTP mode also restarted the deployed
systemd service while that simulator run was active, reconnected, acquired a new control
phase, and observed the same active run ID.
`TestLiveAraControlSessionAndHeartbeat`
also passed on the Pi: Ara heartbeat/pong, same-session socket reconnect, competing
claim rejection (HTTP 409), and release. No telescope or physical-device operation was
issued.

**Profiling RED/GREEN:** `go test -count=1 -run
'^TestHandlerPprofIsOptInAndRequiresBasicAuth$' ./internal/diagnostics` first failed to
compile because `Access.Pprof` did not exist; it passed after opt-in route registration
and credential validation. `go test -count=1 -run
'^TestLoadConfigDiagnosticsPprofRequiresBasicAuth$' ./internal/app` first failed to
compile because `Config.DiagnosticsPprof` was absent; config/env/flag wiring and the
loopback auth gate made it pass. The tests prove disabled 404, unauthenticated 401,
authenticated pprof access, and false/true configuration behavior.

The `--diagnostics-pprof`/`ARA_MCP_DIAGNOSTICS_PPROF` switch is off by default and
configuration rejects it without a diagnostics listener and Basic-auth credentials.
`TestHandlerPprofIsOptInAndRequiresBasicAuth` checks disabled 404, unauthorized 401,
and authenticated index/goroutine profile responses; configuration tests cover missing
credentials/listener and flag-over-environment precedence. On the RPi4 ARM64 service,
enabling it temporarily on loopback yielded 401 without credentials and 200 for the
authenticated pprof index, goroutine dump, and Prometheus scrape. Restoring the service
configuration returned `/debug/pprof/` to 404; profiling remains disabled in the active
service configuration.

**RPi4 deployment and resource evidence (2026-10-06):** Raspberry Pi 4 Model B Rev 1.5,
Debian 13 (trixie), kernel `6.18.34+rpt-rpi-v8`, ARM64, 3.7 GiB RAM, Go 1.27.1 adapter
build; Ara `1.0.0.0` commit `34b59e6de1d5ab0d5afe51ddb6a4206e935e3f4c` and OmniSim
`v0.4.0`. Ara and the loopback-only simulator were active; the selected
`ara-mcp-t06-omnisim` profile used only its simulated camera/filter wheel and disposable
`/tmp/ara-mcp-t06-captures` path. No physical rig or plate-solving/guiding workload ran.
System memory available was about 2.6 GiB; temperature ranged from 60.3–62.8°C during
checks. `vcgencmd get_throttled` reported `0xe0000` (historical throttle/undervoltage/
soft-temperature bits; current bits clear).

The persistent HTTP service used a loopback MCP listener, loopback diagnostics, and
the bounded archive under `/var/lib/ara-mcp/resources`; the environment file was
root-owned mode `0600`. Idle sampling with one live dashboard viewer covered 56 seconds
(19 samples): CPU median 0%, max 0.75% of one core; RSS median 21.9 MiB, max 22.0 MiB;
Go allocation median 2.45 MiB, max 2.97 MiB; 14 goroutines. A 58-second at-limit
dashboard/export stress (20 samples) held four unread SSE clients, rejected the fifth
subscriber with HTTP 503, and completed 24 archive JSONL exports using two concurrent
workers. CPU median was 5.25%, max 11.0%; RSS median 21.8 MiB, max 22.2 MiB; Go
allocation 2.18–3.10 MiB; 15 goroutines. RSS remained well below the provisional busy
budget; at-limit dashboard/export CPU exceeded the provisional 5% busy target. That
stress result is recorded rather than hidden by adjusting the sample; representative
imaging-load/default-limit review remains open. These are dashboard/simulator results,
not a minimum-board recommendation.

The exact-1-MiB MCP image-preview contract test was also cross-built and run on the Pi4:
`TestFramePreviewReturnsMCPImageContent` passed in 0.189s with a 29,292 KiB peak test-
process RSS. This exercises the bounded Ara-client/MCP-image path on ARM64 with a local
fake upstream; it is not a deployed-server measurement or concurrent preview stress.

Native profiling was separately enabled temporarily on that ARM64 service with
loopback-only diagnostics and Basic auth: no-auth pprof returned 401, authenticated
index/goroutine profiles and `/metrics` returned 200, and restoring the configuration
returned pprof to 404. The checked-in configuration defaults profiling off; the active
service was restored to that default. Journald returned structured startup/shutdown/tool
records for the integration runs.

For remote browser validation, diagnostics were temporarily bound to the Pi's LAN
interface with separate Basic auth and a temporary self-signed TLS certificate loaded
using systemd credentials. Chromium loaded the page, local Datastar asset, and live SSE
from `https://192.168.4.44:19090/` (all 200; no third-party origins); the certificate
was explicitly accepted in the browser. TLS/auth configuration was then removed and
the service restored to loopback-only access. A trusted public/private CA chain and
reverse-proxy configuration have not been tested.

**Goal:** demonstrate both intended deployments with reproducible evidence.

**Work:**

- Build the executable for selected local-agent platforms and Linux ARM64. Add
  platform CI coverage where it provides real build/test signal.
- Validate a representative lowest-resource SBC target, including a Pi 3-class
  deployment where feasible. Record CPU, RSS/heap/GC, connections/goroutines,
  backlog, latency, and cleanup under sustained traffic, large allowed previews,
  outages/reconnects, slow clients, and optional telemetry. Account for co-located
  imaging workloads and document measured budgets/defaults and compatibility limits.
- Add a minimal non-root systemd service example and deployment instructions for
  HTTP mode, including endpoint/access configuration and graceful restart behavior.
- Enable archival in the persistent-service example's dedicated data directory;
  document first-release credentials/TLS, end-control-before-update, interrupted/
  unknown recovery behavior, and previous-binary/config rollback.
- Run hardware-free save/read/start/status/failure flows through both transports.
- Define and run opt-in live checks on the chosen Ara version, including a local
  stdio client and an HTTP service beside Ara. Record human-UI handoff behavior.
- Record simulator versus physical-rig evidence, versions, equipment if used,
  adapter commit, operations, and results. Update supported claims accordingly.
- Add opt-in protected native profiling, runtime/process measurements, and a compact
  monitoring recipe. Verify log retrieval/retention, optional scrape/OTLP export,
  failure queries, clean telemetry shutdown, and overhead on Linux ARM64.
- Validate resource sampling, live dashboard SSE, and CSV/JSONL downloads with
  multiple/slow viewers, retained-history limits, simultaneous exports, and blocked
  external networking. Record sampler/UI/export overhead and cleanup on an SBC.

**Deliverables:** deployment guide, reproducible end-to-end checks, and a compact
compatibility/validation record. Add these documents when the workflows exist.

**Acceptance:** documented commands reproduce the tested deployments. Real Ara
validation covers sequence authoring/execution and representative manual actions;
disconnect/reconnect preserves authoritative run state. A cross-build alone does
not earn a hardware-supported claim.
Operators can distinguish process liveness, Ara reachability, control availability,
and actual run state without a mandatory telemetry backend.
Resource-limit tests and target measurements demonstrate bounded steady-state
behavior and headroom; neither a desktop benchmark nor cross-compilation alone
establishes Pi 3/4/5 suitability or a minimum-memory recommendation.

### T11 First release preparation

**Goal:** make the verified implementation installable and understandable.

**Work:**

- Reconcile the README, tool reference, configuration examples, plan status, and
  changelog with actual implemented behavior and recorded compatibility.
- Add binary archives/checksums for the validated targets and a source-build path.
  Start with standard Go builds; add packaging automation only when it reduces real work.
- Document licenses/third-party notices and how network users can obtain the
  corresponding source. Keep credentials and local configuration out of artifacts.
- Choose a release version and release procedure once the scope is verified.

**Deliverables:** release-ready docs, build/artifact procedure, and release notes.

**Acceptance:** a fresh user can install, connect an agent in either supported mode,
and follow the validated sequence recipe. Published capability claims match the
tests and live evidence. Creating tags/releases remains a separately requested action.

**Completion evidence (2026-10-06):** rewrote the README for end users with source
installation, separate stdio and HTTP MCP configuration examples, operation workflow,
Mermaid deployment diagrams, and explicit validation limits. Added the tool reference,
license/source notice index, `v0.1.0` first-version plan, and a release procedure that
cross-builds CI targets into archives with SHA-256 checksums. Added release notes to
the Unreleased changelog. The artifact procedure creates only ignored local `dist/`
files; no tag or release is created. Linux ARM64 runtime evidence is the RPi4/OmniSim
check; other artifact targets are compile-only. No named MCP host or unsupported Ara
version, physical rig, Pi 3, or minimum-memory support is claimed.

### T14 Rich Ara event context

**Goal:** let tools and the dashboard use useful details from Ara's newer event
families without opening an additional observer connection or retaining unbounded
payloads.

**Work:**

- Recheck the target Ara event catalog and publisher payloads for camera exposure
  lifecycle, guider step/session, and autofocus lifecycle events.
- Extend the existing session-bound T04 decoder/projection with only bounded fields
  needed to interpret these events; preserve sequence, timestamp, gap, and replay
  behavior. Never retain raw event JSON, image bytes, or arbitrary payloads.
- Make recent-event tools and the T12 dashboard useful for exposure timing, guider
  measurements/session markers, and autofocus progress/results where supplied.
- Keep the one owned Ara WebSocket as the event source. Outside control, retain the
  existing REST fallback and do not open an unbound subscription.
- Cover known payloads, missing/unknown fields, bounds, replay/deduplication, overflow,
  and gap reconciliation. Keep event labels and retained byte use bounded.

**Deliverables:** bounded event projections and MCP/dashboard rendering for the
selected Ara event families, with decoder and retention regression coverage.

**Acceptance:** events remain newest-first and bounded; oversized or malformed fields
produce the established explicit gap behavior. Reconnect/replay does not duplicate
events, and no second WebSocket is opened. Event-derived activity is evidence of what
Ara reported, not proof of operation completion.

**Completion evidence (2026-10-06):** RED/GREEN coverage added bounded projection
tests for camera exposure start/complete, guider step/session, autofocus probe/result/
collimation, and malformed/oversized event gaps. The new fields pass through the MCP
`get_recent_ara_events` snapshot and dashboard SSE payload; the dashboard renders
exposure, guider, autofocus, and fit/collimation details. Snapshot tests verify nested
measurements cannot mutate retained buffer state. Guider telemetry uses the existing
bounded `equipment` metric category.

The event catalog and publishers were checked at Ara commit
[`29f72ea2246a1343a60724361d271912610b3503`](https://github.com/open-astro/openastro-ara/tree/29f72ea2246a1343a60724361d271912610b3503).
The current Ara `linux-arm64` package was built with .NET SDK 10.0.401 in a container,
installed on the RPi4 as `0.0.1-dev-20261006.1`, and restarted. `/healthz` returned
`ok`; `/server/versions` reported the expected Ara commit; the live WebSocket catalog
advertised all selected exposure, guider, and autofocus event types. The live
`TestLiveAraSequenceStartAndStateWithPinnedOmniSim` flow passed on the RPi4 after the
upgrade, including a camera-simulator `camera.exposure_complete` event with matching
frame ID, exposure seconds, and elapsed milliseconds. The test used its guarded
`ara-mcp-t06-omnisim` profile and disposable capture directory; it did not move a
telescope or exercise physical equipment. Guider/autofocus event payload projections
are source-reviewed and contract-tested, not claimed as live event-source checks.

Focused and final checks passed: `go test -count=1 ./internal/ara ./internal/mcpserver
./internal/diagnostics`, `go test -race -shuffle=on -count=1 ./...`, `go vet ./...`,
`go build ./...`, `go mod tidy -diff`, `go mod verify`, `gofmt -l .`,
`git diff --check`, integration-tag tests with the live URL unset, and cross-builds for
Linux/arm64, Darwin/amd64, Darwin/arm64, and Windows/amd64.

### T15 Autofocus lifecycle tools

**Goal:** let an agent inspect Ara's autofocus run beyond the initial job receipt and
request cancellation with honest outcome semantics.

**Work:**

- Recheck Ara's autofocus state, JPEG frame, cancel, and calibration contracts against
  the endpoint handlers and run tracker; do not infer behavior from DTOs alone.
- Add bounded state and frame reads, including no-frame/not-calibrated states and the
  upstream frame sequence/cache behavior.
- Add cancellation through the existing control/interrupt policy. Account for runs
  started by either MCP or a sequence; report acceptance separately from the eventual
  job/run result and reconcile through Ara state/events.
- Expose calibration reads and recalibration only if their operator effect and
  interaction with active runs are verified; otherwise record the upstream gap.
- Bound JPEG bytes and state response size. Add sanitized observability and tests for
  accepted, conflicting, missing, cancelled, failed, and ambiguous outcomes.

**Deliverables:** autofocus state/frame readers and a verified cancellation flow,
with calibration support only when its contract is established.

**Acceptance:** an agent can inspect a live/recent run and its rendered frame, identify
terminal outcomes from Ara's authoritative state, and cancel without claiming that an
accepted request already stopped the focuser. Frame limits and active-run conflicts
are explicit; cancellation cannot silently replay after an uncertain response.

**Completion evidence (2026-10-06):** Ara state, frame, calibration, cancel, and
recalibrate routes were checked against the tracker and handlers at commit
`29f72ea2246a1343a60724361d271912610b3503`. The client bounds JPEGs at 1 MiB and
surfaces `X-Frame-Seq`; the state tool includes `frame_seq`. Cancel uses T04's reserved
interrupt/intent ledger and immediately reconciles current state; recalibration uses
normal mutation arbitration and refuses active sequence/autofocus runs. Fake-Ara/MCP
tests cover 204/no-frame, 404/uncalibrated, over-limit JPEG, cancellation conflict,
active-run refusal, accepted/result state, and mutation deduplication. The RPi4 read
probe returned autofocus state `idle`, calibration 404, and frame 204; no autofocus
mutation was issued on the Pi.
Focused contracts: `TestGetAutofocusStateWithRequestIDUsesAraContract`,
`TestGetAutofocusFrameWithRequestIDBoundsJPEGAndHandlesNoFrame`,
`TestGetAutofocusCalibrationWithRequestIDUsesAraContract`,
`TestAutofocusCancelAndRecalibrateUseAraRoutes`,
`TestAutofocusReadToolsExposeStateCalibrationAndFrame`, and
`TestAutofocusMutationToolsUseControlAndObserveCancellation`.

### T16 Ara fault history

**Goal:** provide durable diagnostic context beyond the bounded in-memory WebSocket
event window.

**Work:**

- Verify Ara's fault list/detail routes, cursor semantics, filters, retention, and
  wire bounds against the service implementation.
- Add read-only client methods and a tool for bounded cursor pages with useful filters,
  plus an individual fault lookup. Preserve Ara's numeric offset cursor string and avoid
  unbounded fetches.
- Keep this independent of control ownership and do not imply that fault rows are a
  complete event journal or current device state.
- Test pagination, filters, missing records, malformed cursors/responses, and response
  limits; instrument reads without using fault/device IDs as metric labels.

**Deliverables:** cursor-paged fault-history and fault-detail tools with Ara contract
tests and concise tool guidance.

**Acceptance:** an agent can retrieve retained faults without claiming control; page
limits and filter values are validated, and gaps/retention limits are reported without
inventing missing history.

**Completion evidence (2026-10-06):** Ara's handlers and SQLite fault service at commit
`29f72ea2246a1343a60724361d271912610b3503` confirm a 1–200 page limit, decimal offset
cursor, equipment/session/unresolved/fault-type filters, and UUID detail lookup. The
client rejects invalid limits/cursors/filters and malformed response cursors; MCP list
and detail tools are read-only. RED/GREEN client and MCP contract tests cover filters,
pagination, response validation, detail and not-found. A live RPi4 `GET /faults?limit=1`
returned 200 with one retained row; fault detail contents were not copied into test
logs.
Focused contracts: `TestListFaultsUsesBoundedAraCursorAndFilters`,
`TestListFaultsRejectsInvalidCursorAndFiltersBeforeDispatch`,
`TestListFaultsRejectsOutOfRangeLimitAndMalformedResponseCursor`,
`TestGetFaultUsesGuidRoute`, and `TestFaultToolsReadPagesAndDetailsWithoutControl`.

### T17 Guide-camera focus

**Goal:** expose Ara's guide-camera focus loop so an agent can start, observe, and stop
the operation through the daemon that owns the guider camera.

**Work:**

- Verify start/stop/status/frame behavior, request limits, and conflicts with guiding,
  polar alignment, and other camera leases against Ara's service implementation.
- Add explicit start/stop mutations through T04 control and arbitration; do not access
  the guider camera directly or treat an accepted start as completed focus.
- Add status and bounded JPEG-frame readers with no-frame behavior and frame sequence
  handling. Use T14 events where useful, with REST state as the reconciliation source.
- Test lease conflicts, cancellation/stop drain behavior, missing frames, response
  bounds, and uncertain mutation outcomes.

**Deliverables:** guide-camera focus lifecycle and observation tools, using Ara's
existing camera lease and bounded frame API.

**Acceptance:** requests cannot take the camera from guiding or polar alignment;
results distinguish accepted, running, stopped, and failed states. No second camera
client or unbound event connection is created.

**Completion evidence (2026-10-06):** Ara's guide-focus handlers/service at commit
`29f72ea2246a1343a60724361d271912610b3503` confirm request limits, the PHD2 lease,
guiding/polar-align conflicts, synchronous stop drain, status, and bounded JPEG frame.
Start/stop use the owned control mutation dispatcher; start checks the guider, polar
alignment, and active-run state. Status/frame remain read-only and frame bytes are
capped at 1 MiB. Fake-Ara/MCP tests cover accepted start, drained stop, lease conflicts,
status, JPEG and 204 no-frame. The RPi4 status read returned `idle`; start/stop were not
run because `openastro-guider.service` is absent on that host.
Focused contracts: `TestGuideFocusStartPreservesAra400And409WithoutRetry`,
`TestGuideFocusRoutesAndFrameBounds`, `TestGuideFocusFrameNoContentAndOversize`,
`TestGuideFocusToolsExposeStatusAndImage`, and
`TestGuideFocusMutationsUseControlAndAraLease`.

### T18 Plate solving and centering

**Goal:** let an agent request a solve of an Ara-catalogued frame or center a mount on
coordinates using Ara's plate-solve workflow.

**Work:**

- Verify saved-frame solve inputs/results, configured solver/database requirements,
  coordinate units, centering-job identity, cancellation, and conflict behavior against
  Ara's endpoints and backing services.
- Add a saved-frame solve operation without returning FITS data or leaking local
  filesystem paths. Bound solve responses and make missing solver/database states clear.
- Add coordinate centering through the T04 mutation dispatcher as an asynchronous
  mount operation. Return the job receipt, observe authoritative job state, and reconcile
  cancellation, same-target joins, different-target conflicts, active runs, and unknown
  mutation outcomes; never equate HTTP 202 with successful centering.
- Preserve RA hours and declination degrees in schemas, preflight relevant equipment/run
  state, and instrument acceptance and terminal observations separately.
- Test malformed/out-of-range coordinates, job failures/cancellation, API conflicts,
  lost responses, and restart/reconciliation behavior without hardware by default.

**Deliverables:** bounded saved-frame solve and controlled centering tools, documented
with their solver requirements, units, job lifecycle, and limitations.

**Acceptance:** solving a frame does not imply mount movement. Centering is serialized
with other mutations, remains cancellable/reconcilable as Ara-owned work, and reports
only Ara-observed completion. No direct plate solver, telescope driver, or FITS path
access is added to ara-mcp.

**Completion evidence (2026-10-06):** Ara's solve/center/jobs handlers at commit
`29f72ea2246a1343a60724361d271912610b3503` were verified: saved-frame solve returns
only solution metadata; center returns a `center` job, joins identical targets, and
conflicts on a different active target. The adapter validates UUIDs and finite J2000
coordinates, checks telescope/run state, returns accepted jobs for `get_job_status`,
and provides control-arbitrated cancellation with a post-request job observation.
Contract tests cover solve results, 202 job receipts, same-target join, different-target
conflict, unknown outcomes, cancellation, and invalid coordinates. The live RPi4 plate
database endpoint reported zero files; no solve or mount-centering operation was run.
Focused contracts: `TestSolveFrameUsesAraContract`,
`TestCenterAndCancelJobUseAraContracts`, `TestPlateSolveToolsExposeSolveCenterAndCancel`,
and `TestCenterCoordinateValidation`.

## Outstanding verification

The canonical owner/evidence table is
[O1–O7 in the first-release policy](first-release-policy.md#outstanding-verification).
Control, framework, access, retention, and provisional limit choices are resolved;
their implementation/integration evidence is not. Task owners close each item only
with recorded results and update supported claims accordingly.

In particular, Ara baseline/client compatibility, exact operation correlation and
global run/restart evidence, executable palette/preflight inputs, Datastar version
pairing, and SBC measurements remain open. Read-only observer WS enhancement is
non-blocking because REST polling outside control is the selected fallback.

Resolve a decision in the task that needs it. If it has lasting tradeoffs, add a
short decision record under `docs/` and link it here and from the owning guidance.
Do not create empty decision, failure, deployment, or API documents in advance.

## Completion and maintenance

- Keep task IDs stable. Use `Pending`, `In progress`, `Blocked`, or `Complete` in
  the task list, with a short reason for blocked work.
- Update status only after deliverables and acceptance criteria are satisfied.
  Link exact check results, the relevant commit/PR when available, and live evidence.
- If a task exposes an upstream Ara gap, name it and link an issue when one exists.
  Continue independent tasks rather than inventing unsupported behavior.
- Keep verification inside implementation tasks; T10 adds deployment evidence,
  not the first tests for everything written earlier.
- A runtime feature must satisfy the relevant [observability acceptance criteria](observability.md#acceptance-and-delivery)
  before its task is marked complete.
- When capabilities land, update the README and tool reference. This plan is the
  roadmap; it is not a substitute for accurate user-facing documentation.

### T14 event follow-up (#28, #31)

TestMountLimit failed on a missing mount result and passed with gap detection.
TestLegacyGuiderReceipt preserves accepted IDs from older builds.

Implemented for Ara ec9c78a18. Mock socket, SDK and terminal observation tests
cover sequence reasons, mount limits, guide operation correlation, replay
deduplication and missing events. Live event validation remains pending.

### T07 equipment follow-up (#26, #32–34)

TestEndNightLosesControlDuringStatus and TestManualSwapRunBinding caught
unwanted POSTs and passed after moving the checks before final authorization.

TestRotatorHaltObservation failed on the missing tool and passed for a moving
rotator and a later 404 without reissuing the halt.

Implemented against Ara ec9c78a18. Mock SDK and socket checks cover mount
verification, end-of-night power exclusions, manual swaps, halt routes,
tracking and dome controls, End Night run ID replay, manual dark frames and DARKFLAT refusal.
Live verification remains pending. End Night requires no active sequence.
TestEndNightGuardsEquipment reproduced dispatch during warming and passed after the guard, including interrupt availability.

### T07 focus and stack follow-up (#35, #37)

Stop and cancel tests failed on unexpected sequence reads and passed on the
interrupt lane, including contention. TestStartOffsets failed on missing receipt
IDs and passed for valid, missing and malformed job IDs with one dispatch.

Implemented for Ara ec9c78a18. SDK and HTTP fixtures cover mask and offset
commands, separate live view and session stacks, preview size limits, absent
frames, preview sequence numbers, pending job protection and replay. No focusing or stack performance claim on real hardware.

### T07 diagnostics and planning follow-up (#36, #38, #39)

TestTrackingEvents failed on absent usability and TestTrackingProbeSnapshotOwnership
failed on shared state. Both passed after preserving and copying the optional flag.

Added guider, polar alignment, planning and storage tools against ec9c78a18.
Hardware-free MCP and HTTP tests cover 22 registrations and both polar and
tracking event projections, including unconfirmed stops and verified polar error. Go 1.27 vet, race tests and build passed. Physical
polar motion remains unverified.
