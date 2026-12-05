# vehicledetector

Watches the RTSP feed of a parking lot with two vehicles and publishes to an MQTT broker which of
them is parked. Each vehicle has its own fixed spot. You teach the application what its spots look
like through a small web page.

- Runs as one Linux container on low-power x86-64 hardware (reference: Intel N100)
- All settings are environment variables
- Video stays on your host

## Requirements

- A fixed camera with an RTSP stream, ideally at most 1280x720
- **Keyframe interval of 5 seconds or less.** Only keyframes are decoded; a longer interval looks
  like a lost feed.
- Infrared night vision if it has to work at night
- An MQTT broker (MQTT 3.1.1)
- Docker with Compose, or Kubernetes

## Setup

```sh
cp .env.example .env     # camera, broker, vehicle names, spots, VD_UI_PASSWORD
docker compose -f deploy/compose.yaml build
docker compose -f deploy/compose.yaml up -d
```

Check the spot positions on the status page, which outlines them: red is vehicle 1, blue is
vehicle 2. Spots are `x,y,w,h` as fractions of the picture, measured from the top left. Without the
web page, use the `snapshot` command and copy the result out:

```sh
docker compose -f deploy/compose.yaml run --rm vehicledetector snapshot
docker compose -f deploy/compose.yaml cp vehicledetector:/data/snapshot.jpg .
```

Then open `http://<host>:8080`.

## Training

Until a model is active, both vehicles are `unknown`.

1. **Collect pictures.** Use *Save this picture*, or set `VD_CAPTURE_ENABLED=true` to save one
   every 10 minutes and at each state change.
2. **Mark them.** For each spot: *occupied*, *empty* or *unclear*. Keys: `q` `w` `e` for the first
   spot, `a` `s` `d` for the second, `Enter` saves. Include pictures with people, animals, objects
   and shadows in the spots, marked by whether a vehicle is there.
3. **Train.** Detection keeps running meanwhile.
4. **Activate.** Only possible if, for each spot:
   - at least 200 pictures have both spots marked, from 2 or more days
   - all four cases occur (none, first, second, both)
   - accuracy is at least 99% by day and by night
   - at most 5% of results are `unknown`

Cover the weather and light your site really has; this cannot be checked automatically.
Retrain after changing a spot, renaming a vehicle or updating to an image with another network.

## MQTT

With the default prefix `vehicledetector`:

| Topic | Payload |
|-------|---------|
| `vehicledetector/<vehicle>/state` | `present`, `absent` or `unknown` |
| `vehicledetector/availability` | `online` or `offline` |

All messages are plain text, retained, QoS 1.

> **Subscribers: a state is current only while availability is `online`.** After a crash or power
> loss the broker publishes `offline`, but the last states stay retained.

`unknown` means the application cannot judge: feed lost, picture too dark, not confident enough,
or no usable model. It never means absent. A change is published once it has lasted 10 seconds.

Changing a vehicle name or the prefix leaves old retained messages on the broker; delete them there.

### Broker security

| Setting | Effect |
|---------|--------|
| `VD_MQTT_USERNAME`, `VD_MQTT_PASSWORD` | Optional login |
| `VD_MQTT_TLS=true` | Encrypt and verify the certificate (default port 8883) |
| `VD_MQTT_TLS_CA` | PEM text of your own certificate authority |
| `VD_MQTT_TLS_INSECURE=true` | Encrypt but do **not** verify: an impostor broker would be accepted |

## Configuration

All variables and their defaults:
[configuration.md](specs/001-parking-vehicle-detection/contracts/configuration.md).
To change a setting, edit it and recreate the container (`up -d`).

## Commands

Run with the same image and settings, e.g.
`docker compose -f deploy/compose.yaml run --rm vehicledetector evaluate`.

| Command | Purpose |
|---------|---------|
| `serve` | The service (default) |
| `train` | Train and evaluate from the marked pictures |
| `evaluate` | Check the active model against the marked pictures |
| `snapshot` | Save a picture with the spots outlined |
| `healthcheck` | Exit 0 if the running service is healthy |

## Security of the web page

The page shows camera pictures and controls training. It is disabled unless `VD_UI_PASSWORD` is
set. It speaks plain HTTP with Basic authentication and has no protection against password
guessing, so keep it on a trusted network, or put a TLS reverse proxy in front.

## Health and restarts

`GET /healthz` (no login) returns `ok` while the main loop works. Camera or broker outages do not
make it unhealthy.

- **Docker and Compose only mark a hung container unhealthy; they do not restart it.** They do
  restart a crashed one. Add a watcher if you need restarts for hangs.
- **Kubernetes** restarts it through the liveness probe: see `deploy/kubernetes.yaml`.

Run exactly one instance per camera.

## Known limitations

- **A moved camera is not detected.** It can report `absent` for a vehicle that is there. Check the
  outlines on the status page now and then.
- **Obstructions are not detected as such.** A blocked spot is `unknown` only if the picture is too
  dark or the model unsure; otherwise the result can be wrong.
- **Swapped spots are not recognised.** A vehicle in the other spot is reported as that spot's
  vehicle.

## Development

Build and tests run in containers (cgo and ONNX Runtime are needed). `make` is optional:

```sh
docker build --target test .                       # make test
docker build -t vehicledetector:dev .              # make image
docker compose -f test/integration/compose.yaml up --build --abort-on-container-exit --exit-code-from e2e
sh test/integration/image_check.sh vehicledetector:dev
```

On a machine without a C compiler, `go test ./...` runs everything except the backbone parity test.

Specification and design: [specs/001-parking-vehicle-detection](specs/001-parking-vehicle-detection/).

## Third-party model

The image contains ImageNet-pretrained MobileNetV3-small weights from torchvision. torchvision
states that pretrained weights may carry terms derived from their training data and that checking
permission for your use is your responsibility.
