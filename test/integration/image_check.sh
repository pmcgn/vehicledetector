#!/bin/sh
# Checks the release image (FR-019, FR-024, FR-026):
# non-root, no credentials or site settings, nothing missing that would have to
# be downloaded at start, no build tools.
#   sh test/integration/image_check.sh [image]
set -eu
export MSYS_NO_PATHCONV=1 # keep Git Bash from rewriting container paths
image="${1:-vehicledetector:dev}"
fail() { echo "FAIL: $1"; exit 1; }

user=$(docker image inspect --format '{{.Config.User}}' "$image")
case "$user" in ""|root|0) fail "image runs as root" ;; esac
echo "ok: runs as $user"

env=$(docker image inspect --format '{{range .Config.Env}}{{println .}}{{end}}' "$image")
if echo "$env" | grep -q '^VD_'; then fail "image sets VD_ variables"; fi
echo "ok: no settings or credentials in the image environment"

docker run --rm --network none --entrypoint sh "$image" -c '
  set -e
  test -s /usr/lib/libonnxruntime.so
  test -s /opt/vehicledetector/backbone.onnx
  ffmpeg -hide_banner -version >/dev/null
  for tool in python3 go; do
    if command -v "$tool" >/dev/null; then echo "unexpected: $tool"; exit 1; fi
  done
  if find / -xdev -name ".env" 2>/dev/null | grep -q .; then echo "unexpected: .env file"; exit 1; fi
' || fail "image content"
echo "ok: dependencies present, no Python, Go or .env files"

# Without a network and with an unusable configuration it must start and report.
out=$(docker run --rm --network none "$image" 2>&1 || true)
echo "$out" | grep -q VD_RTSP_URL || fail "does not name the missing setting"
echo "ok: names missing settings without network access"

# With a configuration but no network, it must still start and stay healthy.
id=$(docker run -d --network none \
  -e VD_RTSP_URL=rtsp://192.0.2.1/x -e VD_MQTT_HOST=192.0.2.2 \
  -e VD_VEHICLE1_NAME=a -e VD_VEHICLE1_SPOT=0,0,0.5,1 \
  -e VD_VEHICLE2_NAME=b -e VD_VEHICLE2_SPOT=0.5,0,0.5,1 "$image")
trap 'docker rm -f "$id" >/dev/null' EXIT
sleep 8
docker exec "$id" vehicledetector healthcheck || fail "not healthy without network"
start=$(date +%s)
docker stop -t 15 "$id" >/dev/null
[ $(($(date +%s) - start)) -le 10 ] || fail "did not stop within 10 s"
echo "ok: starts offline without downloads and stops promptly"
