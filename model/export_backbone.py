"""Export the MobileNetV3-small feature extractor to ONNX (build time only).

Writes to the output directory:
  backbone.onnx          input "input" 1x3x224x224, output "features" 1x576
  reference_rgb.bin      224x224x3 raw RGB bytes of a synthetic test image
  reference_features.bin 576 little-endian float32, computed in PyTorch

The Go side must reproduce reference_features from reference_rgb (parity test).
"""

import pathlib
import sys

import numpy as np
import torch
import torchvision

MEAN = np.array([0.485, 0.456, 0.406], dtype=np.float32)
STD = np.array([0.229, 0.224, 0.225], dtype=np.float32)


class Features(torch.nn.Module):
    """MobileNetV3-small without its classification layers."""

    def __init__(self, base):
        super().__init__()
        self.features = base.features
        self.avgpool = base.avgpool

    def forward(self, x):
        return torch.flatten(self.avgpool(self.features(x)), 1)


def reference_image():
    y, x = np.mgrid[0:224, 0:224]
    rgb = np.stack([x % 256, y % 256, (x * y) % 256], axis=-1).astype(np.uint8)
    rgb[60:160, 40:180] = (200, 30, 30)
    return rgb


def main(out_dir):
    out = pathlib.Path(out_dir)
    out.mkdir(parents=True, exist_ok=True)

    weights = torchvision.models.MobileNet_V3_Small_Weights.IMAGENET1K_V1
    model = Features(torchvision.models.mobilenet_v3_small(weights=weights)).eval()

    rgb = reference_image()
    normalised = (rgb.astype(np.float32) / 255.0 - MEAN) / STD
    tensor = torch.from_numpy(normalised.transpose(2, 0, 1)[None].copy())

    torch.onnx.export(
        model,
        (tensor,),
        str(out / "backbone.onnx"),
        input_names=["input"],
        output_names=["features"],
        opset_version=18,
        dynamo=True,
        external_data=False,
    )

    with torch.no_grad():
        features = model(tensor).numpy().astype("<f4")
    if features.shape != (1, 576):
        raise SystemExit(f"unexpected feature shape {features.shape}")

    (out / "reference_rgb.bin").write_bytes(rgb.tobytes())
    (out / "reference_features.bin").write_bytes(features.tobytes())


if __name__ == "__main__":
    main(sys.argv[1])
