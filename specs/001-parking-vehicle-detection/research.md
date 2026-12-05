# Research and Decisions

No open clarifications remain. Items marked **Verify** are to be confirmed during implementation;
none of the resource or accuracy figures has been measured yet.

## 1. Language: Go

**Decision**: Go.

**Rationale**: The operator prefers Go, and low resource use has priority. The only ML work is
running one small pretrained network and fitting a logistic regression, which does not need the
Python ecosystem. Go gives one binary, a small memory footprint and good MQTT, TLS and HTTP
support.

**Alternatives**: Python with OpenCV and scikit-learn is quicker for ML experiments and would be
the better choice if the network itself had to be trained, but it uses more memory and gives a
larger image.

## 2. Video input: `ffmpeg` subprocess, keyframes only

**Decision**: Run `ffmpeg` with `-rtsp_transport tcp`, `-threads 1 -flags low_delay -skip_frame nokey` before the input and
`-fps_mode passthrough`, writing PPM images to a pipe. Keep only the newest image.

**Rationale**: Decoding is likely the largest cost. Skipping non-keyframes avoids most of it.
Passthrough stops `ffmpeg` from duplicating frames, which would hide a frozen feed. A subprocess
isolates decoder crashes and avoids native video bindings.

**Consequences**: The camera's keyframe interval must be 5 s or less, shorter than the 10 s loss
timeout. A warning is logged when pictures arrive further apart. Optional VAAPI decoding (`VD_FFMPEG_HWACCEL=vaapi`) uses the N100's graphics.

**Verify**: `ffmpeg` version in the base image; behaviour with the real camera (some H.264
streams with open GOPs expose fewer keyframes this way). A camera that repeats an identical
picture with new keyframes is not detected as frozen by timing alone, so also treat
byte-identical frames as not new.

**Alternatives**: GoCV/OpenCV (large native dependency, decodes every frame); a Go RTSP library
(still needs an H.264/H.265 decoder).

## 3. Detection: pretrained features plus per-spot logistic regression

**Decision**: Crop each spot, resize to the network's input size, run MobileNetV3-small without
its classification layer through ONNX Runtime, and classify the feature vector with an
L2-regularised logistic regression per spot, implemented in Go.

**Rationale**: Learns from a few hundred pictures, trains in about seconds to minutes on a CPU,
and needs no graphics processor. Two crops every 5 s is a very small load.

**Rules around the classifier**:
- Probability of occupied ≥ `VD_MIN_CONFIDENCE` (0.90) is `present`; ≤ 1 − that is `absent`;
  otherwise `unknown`.
- A crop that is nearly black or has almost no contrast is `unknown`.
- Day or night is derived from colour saturation (infrared pictures are grey). One classifier per
  spot covers both; evaluation reports them separately.

**Limits**: An obstruction is only reported as `unknown` if the classifier is unsure or the crop
fails the contrast check. Marked pictures should include people and objects in the spots (FR-004).

**Alternatives**: Reference-picture difference or edge density (brittle); a general object
detector such as YOLO (much heavier, weak on unusual angles and infrared); training or
fine-tuning a network (needs PyTorch and more data).

## 4. Backbone model file

**Decision**: A Docker build stage with pinned Python packages exports the torchvision
MobileNetV3-small ImageNet weights to ONNX. The final image contains only the `.onnx` file.
Preprocessing in Go must match the export (ImageNet mean and standard deviation).

**Versions**: torch 2.15.0, torchvision 0.29.2, onnx 1.23.2 (`model/requirements.txt`).

**Checked**: torchvision's code is BSD 3-Clause. A test confirms that Go and ONNX Runtime
reproduce PyTorch's features. Preprocessing scales each spot crop straight to 224x224 (no centre
crop), identically in training and detection.

**Open**: torchvision states that pretrained weights may carry terms derived from their training
data (ImageNet) and leaves the permission check to the user. This has **not** been cleared.

## 5. Evaluation and activation

**Decision**: Cross-validation with whole calendar days held out (up to 5 folds). Report accuracy of decided results and `unknown` rate, per spot and for day and night. Then fit
the final model on all marked pictures. If any training part (a fold or the final fit) lacks
occupied or empty examples for a spot, training fails with a message naming the spot, the missing
mark and, for a fold, the held-out day.

**Rationale**: Pictures taken minutes apart are nearly identical, so a random split would
overstate accuracy.

**Activation requires** (defaults): at least 200 pictures with both spots marked; all four
presence cases; both day and night; pictures from at least 2 days; for each spot, accuracy ≥ 99% for day and for night
separately, and `unknown` ≤ 5%. Pooled figures never qualify a model. The stored figures are
checked against the gates in force at activation and at every load. Pictures marked unclear are excluded. Weather coverage cannot be checked
automatically and is the operator's responsibility.

## 6. MQTT

**Decision**: `eclipse/paho.mqtt.golang` (MQTT 3.1.1), QoS 1, retained, with Last Will. TLS from
`crypto/tls`, with the optional CA added to the system pool.

**Alternatives**: `eclipse/paho.golang` (MQTT 5, not needed).

## 7. Web frontend

**Decision**: Go `html/template` pages embedded in the binary, a little plain JavaScript for
keyboard marking, HTTP Basic authentication, and `http.CrossOriginProtection` against
cross-site requests.

**Rationale**: No JavaScript build, no extra dependencies.

**Consequence**: Basic authentication over plain HTTP is only suitable on a trusted network; use a
reverse proxy for TLS.

## 8. Storage

**Decision**: Plain files under `VD_DATA_DIR`, written atomically (temporary file, then rename).
A file lock prevents two trainings at once, including one started from the command line.

**Alternatives**: SQLite (not needed at this size).

## 9. Container and health

**Decision**: Multi-stage Dockerfile with a Debian slim runtime containing `ffmpeg`, the ONNX
Runtime library, the backbone and the binary, running as a non-root user. `HEALTHCHECK` calls
`vehicledetector healthcheck`.

**Note**: Docker and Compose only mark a container unhealthy; they do not restart it. The
operator needs a watcher for that, or Kubernetes with a liveness probe.

**Versions**: Go 1.27; `onnxruntime_go` 1.38.0 with ONNX Runtime 1.31.0, taken from the official
PyPI wheel and pinned by hash (the GitHub release downloads were not reachable); paho.mqtt.golang
1.5.2; Debian trixie by digest with `ffmpeg` 7.1.x and `intel-media-va-driver` 25.2.x.

**Open**: the VAAPI driver has not been tried on an N100.

## Sources

- [Node-RED discussion on keyframe extraction load](https://discourse.nodered.org/t/high-cpu-usage-when-extracting-i-frames-from-an-rtsp-stream/64034)
- [Jellyfin issue using keyframe-only decoding with passthrough](https://github.com/jellyfin/jellyfin/issues/11336)
- [FFmpeg ticket on open GOPs](https://lists.ffmpeg.org/pipermail/ffmpeg-trac/2020-July/055327.html)
- [onnxruntime_go](https://github.com/yalue/onnxruntime_go)
- [torchvision MobileNetV3-small](https://docs.pytorch.org/vision/stable/models/generated/torchvision.models.mobilenet_v3_small.html)
