# Implementation Plan: Parking Lot Vehicle Presence Detection

**Branch**: `001-parking-vehicle-detection` | **Date**: 2026-12-04 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/001-parking-vehicle-detection/spec.md`

## Summary

A single Go service in a Linux container. `ffmpeg` decodes only the keyframes of the RTSP feed.
Every 5 seconds each parking spot is cropped from the newest picture, turned into a feature
vector by a small pretrained network, and classified by a per-spot logistic regression that the
operator trains from their own marked pictures. Confirmed states are published as retained MQTT
messages. A server-rendered web page handles picture collection, marking, training and
activation. Details and alternatives are in [research.md](research.md).

## Technical Context

**Language/Version**: Go 1.27

**Primary Dependencies**: standard library (`net/http`, `html/template`, `embed`, `log/slog`,
`crypto/tls`, `image`); `eclipse/paho.mqtt.golang`; `yalue/onnxruntime_go` with the matching
ONNX Runtime shared library; `golang.org/x/image` for resizing; `ffmpeg` as a subprocess.
Exact versions are pinned in `go.mod`, `go.sum` and the Dockerfile during setup.

**Storage**: Files on a mounted volume (pictures, marks, models). No database.

**Testing**: `go test`; integration tests with Docker Compose using a Mosquitto broker and a
MediaMTX RTSP server that replays test footage.

**Target Platform**: Linux x86-64 container on an Intel N100. Docker Compose is the documented
deployment; the HTTP health endpoint also serves Kubernetes probes.

**Project Type**: Long-running service with a small embedded web frontend

**Performance Goals**: change published within 30 s; feed loss within 30 s; hang visible within
60 s

**Constraints**: average at most 25% of one core and peak 512 MB at 1280×720 (SC-009); no
discrete accelerator; all settings from environment variables; nothing downloaded at run time

**Scale/Scope**: one camera, two spots, some hundreds to a few thousand marked pictures

## Constitution Check

*Checked before research and again after design. Constitution version 1.0.0.*

| Principle | Result | How the design meets it |
|-----------|--------|-------------------------|
| I. Resilient Stream Ingestion | Pass | `ffmpeg` is supervised and restarted with bounded backoff; only the newest frame is kept; no new frame for 10 s counts as loss; frame errors are logged, not fatal |
| II. Verifiable Detection | Pass | Per-vehicle result; evaluation grouped by day on marked pictures; activation blocked below thresholds; low confidence gives `unknown` |
| III. Truthful MQTT State | Pass, one accepted risk | Documented contract; retained messages; Last Will; confirmation period. Risk: camera movement (see below) |
| IV. Local Processing and Data Protection | Pass | All local; capture off by default; no images in MQTT; frontend off unless a password is set; credentials redacted from logs |
| V. Simplicity and Testability | Pass, justified additions | Input, detection and output are separate packages behind interfaces; trained model and frontend are justified below |

Development workflow: automated tests cover state determination, debouncing and the MQTT
contract.

## Project Structure

### Documentation (this feature)

```text
specs/001-parking-vehicle-detection/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── configuration.md
│   ├── mqtt.md
│   └── http.md
├── tasks.md             # created by /speckit-tasks
└── validation.md        # results recorded during implementation
```

### Source Code (repository root)

```text
cmd/vehicledetector/     # subcommands: serve, train, evaluate, snapshot, healthcheck
internal/
├── config/              # environment variables, validation, redaction
├── feed/                # ffmpeg supervision, newest frame, loss detection
├── detect/              # spot crop, day/night and darkness checks, features, classifier
├── state/               # confirmation (debounce) state machine
├── publish/             # MQTT, TLS, availability, Last Will
├── store/               # pictures, marks, models, capture rotation
├── train/               # fitting, evaluation, activation gate
├── web/                 # health endpoint, frontend, embedded templates
└── app/                 # wiring, main loop, heartbeat, shutdown
model/export_backbone.py # build-time only: produces the ONNX backbone
test/integration/        # compose setup and end-to-end tests
deploy/compose.yaml
deploy/kubernetes.yaml
Makefile

Dockerfile
.env.example
README.md                # setup and MQTT contract for subscribers
```

Unit tests sit next to their packages (`*_test.go`).

**Structure Decision**: One Go module and one binary. The frontend is part of the binary, so there
is no separate frontend project or JavaScript build.

## Complexity Tracking

| Item | Why needed | Simpler alternative rejected because |
|------|------------|--------------------------------------|
| Trained classifier (Principle V) | Must cope with day, infrared night and weather at 99% accuracy, and the operator asked to control training | Comparing against a reference picture or counting edges needs hand-tuned thresholds that tend to break with shadows, snow and the infrared switch |
| Web frontend | Requested by the operator; marking pictures needs to see them | Command-line marking of hundreds of pictures is impractical |
| Python in a build stage | Exports the pretrained network to ONNX once | Committing or downloading an unverified model file is less reproducible; no Python is in the final image |
| Accepted risk: camera movement is not detected (Principles II, III) | Operator decision in clarification, 2026-12-04 | Not applicable; mitigated only by the operator checking the outlined picture in the frontend |
