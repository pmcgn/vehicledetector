# Configuration Contract (environment variables)

An invalid or missing required value stops the start with a message naming the variable, and
never printing secret values. Durations use Go syntax (`5s`, `10m`).

| Variable | Default | Meaning |
|----------|---------|---------|
| `VD_RTSP_URL` | required | Camera stream, may contain credentials (secret) |
| `VD_VEHICLE1_NAME`, `VD_VEHICLE2_NAME` | required | Names used in topics |
| `VD_VEHICLE1_SPOT`, `VD_VEHICLE2_SPOT` | required | `x,y,w,h` as fractions 0–1, e.g. `0.05,0.40,0.40,0.55` |
| `VD_MQTT_HOST` | required | Broker host name; also checked against the certificate |
| `VD_MQTT_PORT` | `1883`, or `8883` with TLS | |
| `VD_MQTT_USERNAME` | empty | Optional |
| `VD_MQTT_PASSWORD` | empty | Optional (secret); invalid without a username |
| `VD_MQTT_CLIENT_ID` | `vehicledetector` | Must be unique on the broker |
| `VD_MQTT_TOPIC_PREFIX` | `vehicledetector` | No wildcards, no trailing `/` |
| `VD_MQTT_TLS` | `false` | Enable TLS |
| `VD_MQTT_TLS_INSECURE` | `false` | Skip certificate checks |
| `VD_MQTT_TLS_CA` | empty | PEM text of an additional certificate authority |
| `VD_ANALYZE_INTERVAL` | `5s` | Must be shorter than the confirmation period |
| `VD_CONFIRM_PERIOD` | `10s` | |
| `VD_FEED_TIMEOUT` | `10s` | No new picture for this long means feed lost |
| `VD_MIN_CONFIDENCE` | `0.90` | Greater than 0.5 and below 1 |
| `VD_FFMPEG_HWACCEL` | empty | `vaapi` to decode on integrated graphics; falls back to software |
| `VD_DATA_DIR` | `/data` | Mounted volume |
| `VD_CAPTURE_ENABLED` | `false` | Automatic picture saving |
| `VD_CAPTURE_INTERVAL` | `10m` | |
| `VD_CAPTURE_MAX_BYTES` | `1073741824` | Limit for unmarked captured pictures |
| `VD_EVAL_MIN_PICTURES` | `200` | Activation gate |
| `VD_EVAL_MIN_ACCURACY` | `0.99` | Activation gate, per spot, day and night separately |
| `VD_EVAL_MAX_UNKNOWN` | `0.05` | Activation gate |
| `VD_HTTP_PORT` | `8080` | Health endpoint and frontend |
| `VD_UI_USERNAME` | `admin` | |
| `VD_UI_PASSWORD` | empty | Secret; empty disables the frontend |
| `VD_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

The gates apply per spot. A warning is logged at start when any gate is looser than its default,
and a model that no longer meets the gates in force is not used (states are `unknown`).

Lowering the `VD_EVAL_*` gates is meant for testing; production use with lower values departs
from the constitution's accuracy rule.

## Commands

| Command | Purpose |
|---------|---------|
| `vehicledetector serve` (default) | Run the service |
| `vehicledetector train` | Train and evaluate a model from the marked pictures |
| `vehicledetector evaluate` | Evaluate the active model on the marked pictures (includes pictures it was fitted on, so it is a regression check) |
| `vehicledetector snapshot` | Save one picture with the spots outlined, to check positions |
| `vehicledetector healthcheck` | Exit 0 if the local health endpoint is healthy |
