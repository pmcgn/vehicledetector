# Quickstart and Validation

For use once the feature is implemented. Settings: [configuration](contracts/configuration.md).
Messages: [MQTT](contracts/mqtt.md). Pages: [HTTP](contracts/http.md).

## Prerequisites

- Docker with Compose (Docker Desktop must be running on Windows)
- An RTSP camera with a stream of at most 1280×720 and a keyframe interval of 5 s or less
- An MQTT broker, or the test broker in the integration setup

## Run

```sh
cp .env.example .env        # set camera, broker, vehicle names, spots, VD_UI_PASSWORD
docker compose -f deploy/compose.yaml run --rm vehicledetector snapshot   # check spot outlines
docker compose -f deploy/compose.yaml up -d
```

Open `http://<host>:8080`, collect and mark pictures over several days (day and night), train,
then activate.

## Automated checks

```sh
docker build --target test .
docker compose -f test/integration/compose.yaml up --build --abort-on-container-exit --exit-code-from e2e
sh test/integration/image_check.sh vehicledetector:dev
```

Results of the last run: [validation.md](validation.md).

## Validation scenarios

| # | Do | Expect | Covers |
|---|----|--------|--------|
| 1 | Start with an empty data volume and watch `mosquitto_sub -v -t 'vehicledetector/#'` | Both `unknown`, availability `online` | FR-055 |
| 2 | Mark test pictures, train, activate | Results shown; no restart needed | US4 |
| 3 | Train with too few pictures | Not activatable; missed targets listed | FR-054 |
| 4 | Replay the four presence cases | Matching states within 30 s | US1, SC-003 |
| 5 | Stop the camera or test stream | Both `unknown` within 30 s; health stays 200 | SC-004, FR-046 |
| 6 | Restart the stream, then the broker | Correct states within 60 s | SC-005 |
| 7 | `docker compose stop`, then `kill` on a new start | `unknown`+`offline`, then Last Will `offline` | FR-022, FR-011 |
| 8 | Run each TLS and login combination, including own CA | As in US3 scenarios 6–11 | FR-033–038, FR-044 |
| 9 | Unset `VD_UI_PASSWORD` | `/` is 404, `/healthz` is 200 | FR-056 |
| 10 | `go test ./internal/web -run Health` (simulates a stalled loop) | `/healthz` 503 within 60 s | SC-010 |
| 11 | Set a tiny capture limit | Oldest unmarked pictures removed; marked ones kept | FR-048 |
| 12 | Run 24 h on the N100, sampling `docker stats` | CPU average ≤ 25% of one core, memory ≤ 512 MB | SC-009 |
| 13 | Run 7 days | No manual action | SC-006 |
| 14 | With an active model, start, then kill and start again | Correct states within 60 s of each start | SC-008 |

The accuracy targets (SC-001, SC-002) are checked on the training page with the real camera.
