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

## Tutorial: from first start to production

### Training and production are not separate modes

There is one service and no mode setting. What it does depends only on whether a **model is
active**:

| | No active model | Active model |
|---|---|---|
| Published states | `unknown` for both vehicles | `present`, `absent` or `unknown` |
| Saving and marking pictures | yes | yes |
| Training a new model | yes | yes, detection keeps running |

You switch to production by pressing **Activate** on the training page. No restart is needed.

```text
start ──> collect ──> mark ──> train ──> targets met? ──yes──> Activate ──> production
             ^                                │                                │
             └────────────── no ──────────────┘                                │
             └──────────────── improve later: collect, mark, retrain <─────────┘
```

### How training works

A pretrained neural network in the image turns each parking spot into a list of numbers that
describe what it looks like. This network is never changed. Training only fits one small classifier
per spot that learns, from your marks, which descriptions mean *occupied* and which mean *empty*.
That is why it needs no graphics card and is quick.

To measure accuracy, training holds back whole days: it learns from some days and is tested on days
it has not seen, in up to 5 rounds. The accuracy shown comes from these tests. The model you can
activate is then fitted on all marked pictures.

The classifier answers with a probability. Below 90% certainty (`VD_MIN_CONFIDENCE`) either way,
the result is `unknown` rather than a guess. A nearly black or featureless spot is always
`unknown`.

### Step 1: Check the camera and the spots

Do the [setup](#setup) above with `VD_UI_PASSWORD` set, open `http://<host>:8080` and log in (user
`admin` unless you changed `VD_UI_USERNAME`). On the **Status** page:

- *Camera feed* and *MQTT broker* say `connected`.
- *Active model* says `none`, and both vehicles are `unknown`. This is expected.
- Each outline covers its parking spot: red is vehicle 1, blue is vehicle 2.

Get the outlines right **before** collecting pictures. A model only fits the spots and vehicle names
it was trained with. To correct them, edit `.env` and run
`docker compose -f deploy/compose.yaml up -d` again.

### Step 2: Collect pictures

Turn on automatic collection in `.env`, then run `up -d` again:

```sh
VD_CAPTURE_ENABLED=true
VD_CAPTURE_INTERVAL=10m    # the default
```

This saves a picture every 10 minutes and, once a model is active, at each state change. You can
also press **Save this picture** on the Status page at any time, for example right after a vehicle
arrives or leaves.

Collect over **at least 2 days** (counted in UTC), including nights. A week with different weather
gives a better model than two similar days. Make sure that, across your days, you get:

- all four cases: both spots empty, only vehicle 1, only vehicle 2, both vehicles
- each spot both occupied and empty on **more than one day**, otherwise training cannot hold a day
  back
- day and night pictures of each

Unmarked pictures are limited to 1 GiB (`VD_CAPTURE_MAX_BYTES`); while collection is on, the oldest
are deleted first. Marked pictures are never deleted automatically.

### Step 3: Mark the pictures

Open **Pictures** and click a picture. For each spot choose:

| Mark | Meaning | Keys, vehicle 1 | Keys, vehicle 2 |
|------|---------|-----------------|-----------------|
| occupied | the vehicle is there | `q` | `a` |
| empty | no vehicle there | `w` | `s` |
| unclear | you cannot tell; not used for training | `e` | `d` |

`Enter` saves and opens the next unmarked picture. **Delete picture** removes useless ones.

- Mark **both** spots. Only pictures with both marked *occupied* or *empty* count towards the 200.
- Mark what is visible, not what you know. Use *unclear* for pitch-black spots: marked otherwise,
  they count as `unknown` results against the 5% limit.
- Keep pictures with people, animals, objects and shadows in the spots, marked by whether a vehicle
  is there.

### Step 4: Train

Open **Training**. The table shows how many marks you have per spot, by day and by night; fill the
gaps first. Then press **Train** and use *Refresh* until the last run says `succeeded` or `failed`.
A failure names what is missing, for example marked pictures from only one day.

### Step 5: Read the result

Each run adds a model with its accuracy and `unknown` rate per spot. It can be activated only if:

- at least 200 pictures have both spots marked, from 2 or more days
- all four cases occur
- for each spot, accuracy is at least 99% by day **and** by night
- for each spot, at most 5% of results are `unknown`

Otherwise the page says *Cannot be activated* and lists what was missed:

| Missed target | What to do |
|---------------|------------|
| too few pictures or days, a case missing | collect and mark more |
| accuracy too low | check for wrong marks; add pictures of the conditions that go wrong |
| `unknown` rate too high | add similar pictures; mark black spots *unclear*; check night lighting |

Training does not change what is running. The previous model, if any, stays active until you
activate another one.

The targets can be loosened with `VD_EVAL_*`. That is for trying things out: the application warns
about it at start, and the published states are then less trustworthy.

### Step 6: Switch to production

Press **Activate** on the model. Within about 30 seconds:

1. the Status page shows the active model, and the states change from `unknown` to `present` or
   `absent`
2. the states are published to MQTT

Compare them with the real lot for a few days. You can watch them with:

```sh
mosquitto_sub -h <broker> -t 'vehicledetector/#' -v
```

The active model survives restarts. Keep the data volume: `docker compose down -v` deletes the
pictures and models.

You may now set `VD_CAPTURE_ENABLED=false`. Leaving it on makes later improvements easier.

### Step 7: Improve, roll back or stop

- **Improve:** when a result is wrong or often `unknown`, save such pictures, mark them, train
  again and activate the new model. Detection continues with the old one until then.
- **Check:** `evaluate` tests the active model against all marked pictures, including ones it
  learned from, so it finds regressions but does not measure accuracy on new pictures:
  `docker compose -f deploy/compose.yaml run --rm vehicledetector evaluate`
- **Roll back:** press **Activate** on an older model, if it still meets the targets.
- **Back to no model:** there is no button. Delete the pointer to the active model; both states
  become `unknown`, and pictures and models are kept:
  `docker compose -f deploy/compose.yaml exec vehicledetector rm /data/models/active`
- **Retrain after** changing a spot, renaming a vehicle or updating to an image with another
  network. The old model is then rejected and the states are `unknown` until you activate a new one.
  After moving a spot, check the marks of older pictures; the page warns you on each.
- **After moving the camera,** correct the spots and collect new pictures. A moved camera is not
  detected.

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
