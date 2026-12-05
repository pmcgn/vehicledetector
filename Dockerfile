# syntax=docker/dockerfile:1

ARG GO_IMAGE=golang:1.27-trixie@sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28
ARG DEBIAN_IMAGE=debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0
ARG PYTHON_IMAGE=python:3.12-slim@sha256:5b5fe805d367f8f5a359ded6ab2652b7f9a206453ee6ee789c0045ba6ec15016
# MediaMTX 1.22.1, used by the end-to-end tests only
ARG MEDIAMTX_IMAGE=bluenviron/mediamtx@sha256:6f34ff2cb70de9822abf090b51e9a99cebf90f763b764e2364931df9cc27219a

FROM ${MEDIAMTX_IMAGE} AS mediamtx

# --- backbone: export the pretrained network to ONNX (Python is not in the final image)
FROM ${PYTHON_IMAGE} AS backbone
WORKDIR /src
COPY model/requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY model/export_backbone.py .
RUN python export_backbone.py /out

# --- ortlib: the ONNX Runtime shared library from the official wheel, pinned by hash
FROM ${PYTHON_IMAGE} AS ortlib
WORKDIR /tmp/ort
RUN echo "onnxruntime==1.31.0 --hash=sha256:5e129d6c56abd53e659cb70f00a108d6824086470ff99c2e47a82e5786563db3" > req.txt \
 && pip download --no-deps --require-hashes -r req.txt -d . \
 && python -c "import glob, zipfile; zipfile.ZipFile(glob.glob('*.whl')[0]).extract('onnxruntime/capi/libonnxruntime.so.1.31.0', '.')" \
 && mkdir /out && cp onnxruntime/capi/libonnxruntime.so.1.31.0 /out/libonnxruntime.so

# --- base for build and test
FROM ${GO_IMAGE} AS gobase
WORKDIR /src
COPY --from=ortlib /out/libonnxruntime.so /usr/lib/libonnxruntime.so
COPY --from=backbone /out/ /opt/vehicledetector/
ENV VD_TEST_ONNX_LIB=/usr/lib/libonnxruntime.so VD_TEST_MODEL_DIR=/opt/vehicledetector
COPY go.mod go.sum ./
RUN go mod download

FROM gobase AS test
COPY . .
RUN go vet ./... && go test ./...

FROM gobase AS build
ARG VERSION=dev
COPY . .
RUN CGO_ENABLED=1 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/vehicledetector ./cmd/vehicledetector

# --- runtime
FROM ${DEBIAN_IMAGE} AS runtime
ARG VERSION=dev
LABEL org.opencontainers.image.title="vehicledetector" org.opencontainers.image.version="${VERSION}"
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      'ffmpeg=7:7.1.*' 'intel-media-va-driver=25.2.*' ca-certificates libstdc++6 \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --system --uid 10001 --user-group --no-create-home vehicledetector \
 && mkdir /data && chown vehicledetector:vehicledetector /data
COPY --from=ortlib /out/libonnxruntime.so /usr/lib/libonnxruntime.so
COPY --from=backbone /out/backbone.onnx /opt/vehicledetector/backbone.onnx
COPY --from=build /out/vehicledetector /usr/local/bin/vehicledetector
USER vehicledetector
VOLUME ["/data"]
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=5s --start-period=20s --retries=2 CMD ["vehicledetector", "healthcheck"]
ENTRYPOINT ["vehicledetector"]
CMD ["serve"]

# --- end-to-end tests: the release image plus a broker, an RTSP server and the tests
FROM gobase AS e2ebuild
COPY . .
RUN CGO_ENABLED=1 go test -c -tags e2e -o /out/e2e.test ./test/integration

FROM runtime AS e2e
USER root
RUN apt-get update && apt-get install -y --no-install-recommends mosquitto && rm -rf /var/lib/apt/lists/*
COPY --from=mediamtx /mediamtx /usr/local/bin/mediamtx
COPY test/integration/mosquitto.conf test/integration/mediamtx.yml /etc/e2e/
COPY --from=e2ebuild /out/e2e.test /usr/local/bin/e2e.test
WORKDIR /tmp
ENTRYPOINT ["e2e.test"]
CMD ["-test.v", "-test.timeout=15m"]

# Keep the release image as the default target.
FROM runtime AS release
