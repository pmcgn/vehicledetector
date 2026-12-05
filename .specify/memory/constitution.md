<!--
Sync Impact Report (temporary; remove before committing)
- Version change: unfilled template → 1.0.0 (initial adoption)
- Modified principles: none (initial adoption)
- Added principles:
  - I. Resilient Stream Ingestion
  - II. Verifiable Detection
  - III. Truthful MQTT State
  - IV. Local Processing and Data Protection
  - V. Simplicity and Testability
- Added sections: Operational Constraints, Development Workflow, Governance
- Removed sections: none
- Follow-up TODOs: none
- Defaults chosen without explicit user input (please review):
  - All rules beyond the RTSP input, two-vehicle detection and MQTT output
  - Language, libraries and target hardware left to implementation planning
  - Lightweight governance (no mandatory pull request review, no mandatory test-first)
  - Ratification date set to the date of this first version
-->

# vehicledetector Constitution

vehicledetector receives an RTSP video feed of a parking lot used by two known vehicles,
determines which of those vehicles is present, and publishes the result to an MQTT broker.

## Core Principles

### I. Resilient Stream Ingestion

- The application MUST run unattended and MUST reconnect automatically after the RTSP stream
  or the MQTT connection is lost, using a bounded retry delay.
- Detection MUST use current frames. Buffered or frozen frames MUST NOT be reported as the
  present state; a stream that stops delivering new frames counts as lost.
- A failure while processing a frame MUST be logged and MUST NOT terminate the application.

Rationale: cameras and networks drop out routinely, and nobody is watching the process.

### II. Verifiable Detection

- The result MUST state presence for each of the two vehicles individually, covering all four
  cases: neither, only the first, only the second, and both.
- Detection MUST be evaluated against labelled frames from the real camera view, including all
  four cases and the lighting and weather conditions the site experiences.
- Each feature specification that affects detection MUST set a measurable accuracy threshold,
  and a change MUST NOT be accepted if it fails that threshold.
- When the application cannot decide with sufficient confidence, it MUST report `unknown`
  instead of guessing.

Rationale: without labelled footage there is no way to tell an improvement from a regression.

### III. Truthful MQTT State

- Topics and payloads are a public contract. They MUST be documented, and a breaking change to
  them MUST be called out with migration notes.
- A subscriber MUST be able to distinguish `present`, `absent`, and `unknown`. Loss of the
  video stream MUST yield `unknown`, never `absent`.
- State messages MUST be retained, and the application's availability MUST be published using
  an MQTT Last Will and Testament.
- Single-frame fluctuations MUST NOT cause state changes; a change MUST be confirmed over a
  configurable number of frames or period of time.

Rationale: consumers may automate actions on these messages, so stale or flapping state does
real harm.

### IV. Local Processing and Data Protection

- Video frames MUST be processed on infrastructure the operator controls and MUST NOT be sent
  to third-party services.
- Frames MUST NOT be stored by default. Capturing frames for evaluation or debugging MUST be
  explicitly enabled.
- MQTT messages MUST carry detection results and status only, never images.
- RTSP and MQTT credentials MUST be supplied through configuration kept out of version control
  and MUST NOT appear in logs.
- Real camera footage MUST NOT be committed to a public repository.

Rationale: a camera on a parking lot can record people and license plates.

### V. Simplicity and Testability

- The simplest detection approach that meets the accuracy threshold MUST be preferred. Added
  complexity, such as training a custom model, MUST be justified in the implementation plan.
- Scope is one camera and two vehicles. Support for more MUST NOT be built until a
  specification requires it.
- Stream input, detection, and MQTT output MUST be separable, so that each can be tested
  without a live camera or a production broker.

Rationale: the problem is narrow, and a small solution is easier to keep running.

## Operational Constraints

- Input is an RTSP video stream; output is published to an MQTT broker.
- Stream address, broker settings, topics, detection regions, and thresholds MUST be
  configurable without code changes.
- Logs MUST record connection changes, state changes, and errors with timestamps.
- Language, libraries, and target hardware are chosen during implementation planning and MUST
  be recorded in the implementation plan.

## Development Workflow

- Features follow the Spec Kit flow: specify, plan, tasks, implement.
- Each implementation plan MUST include a check against the principles above.
- Automated tests MUST cover state determination, debouncing, and the MQTT payload contract,
  and MUST pass before a change is considered complete.
- Changes affecting detection MUST include the evaluation result required by Principle II.

## Governance

- This constitution takes precedence over other project practices. A deviation MUST be
  documented and justified in the affected implementation plan.
- Amendments are made by editing this file, stating what changed and why, and updating the
  version and amendment date.
- Versioning is semantic: MAJOR for removing or redefining a principle, MINOR for adding a
  principle or section or materially expanding one, PATCH for clarifications and wording.
- Compliance MUST be checked when each plan is written and again before a feature is declared
  complete.

**Version**: 1.0.0 | **Ratified**: 2026-12-04 | **Last Amended**: 2026-12-04
