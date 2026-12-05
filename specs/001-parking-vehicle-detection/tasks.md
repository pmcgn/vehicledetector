# Tasks: Parking Lot Vehicle Presence Detection

**Input**: Design documents from `specs/001-parking-vehicle-detection/` (`plan.md`, `spec.md`,
`research.md`, `data-model.md`, `contracts/`, `quickstart.md`)

**Tests**: Included. The constitution requires automated tests for state determination,
debouncing and the MQTT payload contract. Unit tests are written in the same task package as the
code (`*_test.go`); test tasks listed first in a story are written first and must fail first.

**Order**: User Story 4 (training, P1) comes before User Story 1 (detection, P1), because
detection needs an activated model.

## Format: `[ID] [P?] [Story] Description`

`[P]` = may run in parallel with its neighbours (different files, no unfinished dependency).

## Phase 1: Setup

- [X] T001 Initialize the git repository and create `.gitignore` and `.dockerignore` excluding `.env`, `data/`, `*.onnx`, binaries and any camera pictures (FR-019, FR-023)
- [X] T002 Initialize the Go 1.27 module in `go.mod` and create the directory layout from `plan.md` (`cmd/vehicledetector/`, `internal/*`, `model/`, `test/integration/`, `deploy/`)
- [ ] T003 [P] Write `model/export_backbone.py` and `model/requirements.txt` (pinned) exporting torchvision MobileNetV3-small without its classification layer to ONNX, plus a reference input and feature vector for a parity test; confirm the license of code and weights and record it in `research.md` §4
- [X] T004 Write the multi-stage `Dockerfile`: backbone export stage, Go build stage, Debian slim runtime with pinned `ffmpeg`, Intel VAAPI driver and ONNX Runtime library, non-root user, version label; select the matching `onnxruntime_go` and ONNX Runtime versions, pin them in `go.mod`, and record them in `research.md` §9
- [X] T005 [P] Write `.env.example` and `deploy/compose.yaml` (data volume, port, restart policy, optional `/dev/dri` device commented out) following `contracts/configuration.md`
- [X] T006 [P] Add a `Makefile` with `build`, `test` (`go test ./...` inside a container that has the ONNX Runtime library), `vet` and `image` targets

## Phase 2: Foundational (blocks all user stories)

- [X] T007 Implement loading and validation of every variable in `contracts/configuration.md` in `internal/config/config.go`, with tests in `internal/config/config_test.go`; cover `data-model.md` `Vehicle.index`, `Vehicle.name`, `Vehicle.spot`; interval shorter than confirmation period; password without username; unreadable CA; errors name the variable and never print secrets
- [X] T008 [P] Implement `log/slog` JSON logging to stdout and redaction of the RTSP URL credentials and passwords in `internal/config/logging.go`, with tests in `internal/config/logging_test.go` (FR-015, FR-020)
- [X] T009 [P] Implement the PPM stream parser and newest-frame holder in `internal/feed/frame.go` with tests in `internal/feed/frame_test.go`, per `data-model.md` `Frame` (byte-identical pictures do not refresh the arrival time)
- [X] T010 Implement `ffmpeg` supervision in `internal/feed/ffmpeg.go` using the options in `research.md` §2: keyframes only, passthrough, optional VAAPI with software fallback, restart with backoff capped at 30 s, redacted stderr, loss reported after `VD_FEED_TIMEOUT`; log feed connect, loss and errors, and warn when pictures arrive more than 5 s apart
- [X] T011 [P] Implement spot cropping, day/night detection from colour saturation, and the dark/low-contrast check in `internal/detect/crop.go` with tests in `internal/detect/crop_test.go`
- [X] T012 Implement ONNX feature extraction behind an interface in `internal/detect/features.go`, including resize and ImageNet normalisation and a `backbone_id`; add the parity test against T003's reference vector in `internal/detect/features_test.go`
- [X] T013 [P] Implement the per-spot logistic classifier prediction and confidence thresholds in `internal/detect/classify.go` with tests in `internal/detect/classify_test.go`, per `data-model.md` `Observation` and `research.md` §3
- [X] T014 [P] Implement atomic file writes, id format validation and the data directory layout (including a missing or read-only directory) in `internal/store/store.go` with tests in `internal/store/store_test.go`
- [X] T015 Create the subcommand dispatcher (`serve` default, `train`, `evaluate`, `snapshot`, `healthcheck`) in `cmd/vehicledetector/main.go` and the application skeleton with signal handling and main loop in `internal/app/app.go`

**Checkpoint**: the image builds, configuration is validated and frames arrive from a test feed.

## Phase 3: User Story 4 - Train the Detection (P1)

**Goal**: collect and mark pictures, train, evaluate and activate a model in the browser.

**Independent Test**: starting with no model, collect and mark pictures from a test feed, train and
activate; the training page shows metrics and the active model.

- [X] T016 [P] [US4] Implement picture save, list, mark, delete and the move from `captures/` to `dataset/` in `internal/store/pictures.go` with tests in `internal/store/pictures_test.go`, per `data-model.md` `Picture.id`, `Picture.image`, `Picture.source`, `Picture.night`, `Picture.marks`, `Picture.spot_hash`
- [X] T017 [US4] Implement interval capture and oldest-first rotation of unmarked captures in `internal/store/capture.go` with tests in `internal/store/capture_test.go` (FR-016, FR-048); a failed save is logged only
- [X] T018 [P] [US4] Implement model save, load, list and the `models/active` pointer in `internal/store/models.go` with tests in `internal/store/models_test.go`, per `data-model.md` `Model.id`, `Model.per spot`, `Model.backbone_id`, `Model.spot_hash`, `Model.metrics`, `Model.qualified`, `Model.failures` (the last two computed from stored metrics against the current gates)
- [X] T019 [P] [US4] Implement L2-regularised logistic regression fitting in `internal/train/fit.go` with tests in `internal/train/fit_test.go`
- [X] T020 [P] [US4] Implement day-held-out cross-validation, metrics and the activation gate in `internal/train/evaluate.go` with tests in `internal/train/evaluate_test.go`, per `research.md` §5 (gates apply per spot, each missed target produces a message, missing examples fail the training; the gate check is a function reusable on stored metrics)
- [X] T021 [US4] Implement the single training job with file lock, cached features, limited inference threads, bounded memory (SC-009) and a separate feature session in `internal/train/job.go`, per `data-model.md` `Training job`
- [X] T022 [US4] Implement the HTTP server with Basic authentication, 404 for all frontend paths without `VD_UI_PASSWORD`, `http.CrossOriginProtection` and id validation in `internal/web/server.go`, with tests in `internal/web/server_test.go` (`contracts/http.md`, FR-056)
- [X] T023 [US4] Implement the status page, outlined `/snapshot.jpg` and manual save in `internal/web/status.go` and `internal/web/templates/status.html` (FR-049, FR-050)
- [X] T024 [US4] Implement picture list, marking page with keyboard shortcuts, image, marks and delete in `internal/web/pictures.go` (with guidance to include people, animals, objects and shadows in the spots, and a hint when `spot_hash` differs), `internal/web/templates/pictures.html`, `internal/web/templates/mark.html` and `internal/web/static/mark.js` (FR-050, FR-051)
- [X] T025 [US4] Implement the training page, start (409 when running) and activation (409 when the current gates are missed or the model is mismatched) in `internal/web/training.go` and `internal/web/templates/training.html` (FR-052 to FR-054)
- [X] T026 [US4] Implement the `train`, `evaluate` and `snapshot` commands in `cmd/vehicledetector/admin.go` (FR-032)
- [X] T027 [US4] Wire feed, store, capture, training and web server into `internal/app/app.go`

**Checkpoint**: a qualified model can be created and activated through the browser. Story
scenarios 1 and 4 (effect on published states) are verified after US1, scenario 6 (health
endpoint) after US3.

## Phase 4: User Story 1 - Know Which Vehicle Is Present (P1)

**Goal**: publish `present` or `absent` per vehicle to MQTT.

**Independent Test**: replay test footage with an active model and compare the retained MQTT
states with the footage (`quickstart.md` scenario 4).

- [X] T028 [P] [US1] Write table-driven tests for `unknown` at start and confirmed `present`/`absent` transitions in `internal/state/machine_test.go`, per `data-model.md` `Published state`
- [X] T029 [P] [US1] Write contract tests for topics, exact payloads, QoS 1 and retain flags in `internal/publish/contract_test.go` using a fake client (`contracts/mqtt.md`)
- [X] T030 [US1] Implement confirmation of `present` and `absent` only (other triggers follow in T036) with an injectable clock in `internal/state/machine.go` (FR-007)
- [X] T031 [US1] Implement plain MQTT connect and retained state publishing, never blocking the main loop, logging connection changes and publish errors, in `internal/publish/mqtt.go` (FR-009, FR-010)
- [X] T032 [US1] Implement the analysis cycle in `internal/detect/analyze.go`: load the active model, reload it when `models/active` changes, check `backbone_id`, `spot_hash` and the current gates, warn at start when gates are looser than default, analyse the newest frame, report `unknown` without a model (FR-002, FR-040, FR-041, FR-055), with tests in `internal/detect/analyze_test.go`
- [X] T033 [US1] Wire analysis, state machine, publisher, state-change capture and the status page values into `internal/app/app.go`; log state changes and errors, recover from panics in analysis and continue (FR-015, FR-017)

**Checkpoint (MVP)**: states follow the test footage on the broker.

## Phase 5: User Story 2 - Trust the Published State (P2)

**Goal**: subscribers can tell absence from blindness and from a stopped application.

**Independent Test**: stop the feed, darken the picture, stop and kill the application, and check
states and availability (`quickstart.md` scenarios 1, 5, 7).

- [X] T034 [P] [US2] Add tests for immediate `unknown` on feed loss, missing model and shutdown, and for brief disturbances not changing state, in `internal/state/machine_unknown_test.go`
- [X] T035 [P] [US2] Add contract tests for availability, Last Will, publish order on connect and on orderly stop in `internal/publish/availability_test.go`
- [X] T036 [US2] Implement immediate `unknown` triggers and confirmed `unknown` for low confidence and dark pictures in `internal/state/machine.go` (FR-006, FR-008)
- [X] T037 [US2] Implement availability and Last Will in `internal/publish/mqtt.go` (FR-011)
- [X] T038 [US2] Implement orderly shutdown (both `unknown`, `offline`, stop `ffmpeg`, exit within 10 s) and `unknown` at start in `internal/app/shutdown.go` (FR-022, FR-027)

**Checkpoint**: no scenario leaves a stale state marked as online.

## Phase 6: User Story 3 - Run Unattended (P3)

**Goal**: survive outages, secure the broker connection and expose health.

**Independent Test**: `quickstart.md` scenarios 5, 6, 8, 9, 10.

- [X] T039 [P] [US3] Add TLS and login tests against an in-process TLS listener with generated certificates in `internal/publish/tls_test.go`, covering spec User Story 3 scenarios 6 to 11
- [X] T040 [US3] Implement TLS, insecure flag, additional CA, optional username and password, the required warnings and no fallback in `internal/publish/tls.go` (FR-033 to FR-038, FR-044)
- [X] T041 [US3] Implement broker reconnect with backoff capped at 30 s and republish of only the latest states in `internal/publish/mqtt.go`, with tests in `internal/publish/reconnect_test.go` (FR-013, FR-030)
- [X] T042 [US3] Implement the main loop heartbeat in `internal/app/heartbeat.go` and unauthenticated `GET /healthz` in `internal/web/health.go`, with tests in `internal/web/health_test.go` including a stalled heartbeat and a feed outage (FR-045 to FR-047, SC-010)
- [X] T043 [US3] Implement the `healthcheck` command in `cmd/vehicledetector/healthcheck.go` and add `HEALTHCHECK` to `Dockerfile`


**Checkpoint**: all user stories work.

## Phase 7: Polish and Validation

- [X] T044 Create `test/integration/compose.yaml`, `test/integration/mosquitto.conf` and a script generating synthetic day and infrared test footage (no real camera footage) served by MediaMTX (FR-025, FR-031)
- [X] T045 Write end-to-end tests for `quickstart.md` scenarios 1 to 7, 11 and 14 (SC-008) in `test/integration/e2e_test.go`, pre-loading marked synthetic pictures with ids backdated over at least 2 days (all four cases, day and infrared) and lowering `VD_EVAL_*` gates for test data only
- [X] T046 [P] Write `README.md`: setup, camera keyframe interval, configuration, MQTT contract and subscriber rule, training workflow, frontend security, health restarts in Docker versus Kubernetes, marking guidance (people, animals, shadows), known limitations (camera movement, swapped spots, obstruction) (FR-012)
- [X] T047 [P] Add `deploy/kubernetes.yaml` with one replica, `Recreate` strategy, liveness probe on `/healthz`, secret-based environment and a data volume (FR-029)
- [X] T048 [P] Verify the final image contains no credentials or site settings, runs as non-root and makes no downloads at start; document the check in `test/integration/image_check.sh` (FR-019, FR-024, FR-026)
- [X] T049 Run `quickstart.md` on the build machine and record results in `specs/001-parking-vehicle-detection/validation.md`
- [ ] T050 Measure CPU and memory on the N100 over 24 h and run 7 days unattended (`quickstart.md` scenarios 12, 13; SC-006, SC-009), including peak memory during a training run; record in `validation.md` (needs the operator's hardware and camera)
- [ ] T051 Collect and mark real pictures, train, and record the accuracy and `unknown` rate (SC-001, SC-002) in `validation.md` (needs the operator, over at least 2 days and nights)

## Dependencies and Execution Order

```text
Setup (1) → Foundational (2) → US4 (3) → US1 (4) → US2 (5) → US3 (6) → Polish (7)
```

- Phases 1 and 2 block everything else.
- US1 needs the model store, features and classifier; end to end it needs a model from US4.
- US2 extends US1's state machine and publisher.
- US3 extends the publisher and web server. T039, T040, T042 do not depend on US2 and could be
  done earlier; T041 must follow T037 (same file).
- T044 can start any time after Phase 1.

## Parallel Examples

| Phase | Can run together |
|-------|------------------|
| Setup | T003, T005, T006 |
| Foundational | T008, T009, T011, T013, T014 (after T007 where they read configuration) |
| US4 | T016, T018, T019, T020 |
| US1 | T028, T029 |
| US2 | T034, T035 |
| US3 | T039 with T042 |
| Polish | T046, T047, T048 |

## Implementation Strategy

1. **MVP**: Phases 1 to 4 (T001 to T033). It detects and publishes, but is not yet safe for
   automations: no availability, shutdown handling, TLS or health.
2. Add US2 before letting anything act on the messages.
3. Add US3 before running unattended.
4. Finish with Phase 7. T050 and T051 need the real hardware and camera.
