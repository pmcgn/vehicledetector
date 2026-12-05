# Validation Results

Recorded 2026-12-04 on the build machine (Windows 11, Docker Desktop, x86-64, 16 threads). This
is **not** the N100 and **no real camera** was used: all footage is synthetic.

## Automated checks

| Check | Result |
|-------|--------|
| `go vet` and `go test ./...` (Windows, without cgo) | pass; backbone parity test not built |
| `docker build --target test` (Linux, with cgo) | pass |
| Backbone parity, Go and ONNX against PyTorch | pass |
| End-to-end tests (`test/integration`) | pass |
| `test/integration/image_check.sh` | pass |
| `deploy/compose.yaml` (config), `deploy/kubernetes.yaml` (kubeconform) | valid; not deployed |

Not run: the `Makefile` targets (`make` is not installed here).

## Quickstart scenarios

| # | Result | Note |
|---|--------|------|
| 1 | pass | |
| 2 | pass | 96 synthetic pictures, `VD_EVAL_MIN_PICTURES=40` |
| 3 | pass | |
| 4 | pass | all four cases, day and grey night; about 20 s per change (limit 30 s) |
| 5 | pass | `unknown` after about 6 s; health stayed 200 |
| 6 | pass | feed recovery 27 s, broker recovery 3 s (limit 60 s) |
| 7 | pass | |
| 8 | partly | covered by `internal/publish/tls_test.go` against an in-process broker, not Mosquitto |
| 9 | pass | |
| 10 | pass | unit test with a simulated stalled loop; a really hung process was not tried |
| 11 | pass | |
| 12 | **open** | needs the N100 |
| 13 | **open** | needs 7 days of operation |
| 14 | pass | correct states 16 s after start |

The end-to-end camera sends a keyframe every 5 s, the longest allowed interval.

## Resource indication (not SC-009)

1280x720 at 10 pictures/s, keyframe every 2 s, measured over 4 minutes:

| Process | CPU, percent of one core | Peak memory |
|---------|--------------------------|-------------|
| service | 0.5 | 100 MB (93 MB after training on 400 pictures) |
| ffmpeg | 0.9 | 77 MB |

Measure on the N100 with:

```sh
docker build --target e2e -t vehicledetector:e2e .
docker run --rm -e E2E_MEASURE=5m vehicledetector:e2e -test.run Resources -test.v -test.timeout=0
```

## Accuracy (SC-001, SC-002)

**Open.** The synthetic scenes only show that the pipeline works; they say nothing about accuracy
on a real parking lot.

## Not checked

- The web pages were tested by their responses, not looked at in a browser.
- Integrated-graphics decoding (`VD_FFMPEG_HWACCEL=vaapi`).
- A real RTSP camera, including H.265.
