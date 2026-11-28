"""Convert the optional LAION fingerprint model offline for native inference."""
import argparse
from pathlib import Path
import sys
import types

import torch
import torch.nn.functional as F
from onnxruntime.quantization import QuantType, quantize_dynamic


def exportable_front(self, audio):
    padded = F.pad(audio.unsqueeze(1), (256, 256), mode="reflect").squeeze(1)
    frames = padded.index_select(1, self.sample_indices).reshape(-1, 100, 400)
    spectrum = frames @ self.basis
    power = spectrum[..., :257].square() + spectrum[..., 257:].square()
    mel = power @ self.fb
    level = mel.mean(dim=(1, 2), keepdim=True).clamp_min(1e-12)
    return torch.log(mel / level + self.floor) * .25


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("model_dir", type=Path)
    p.add_argument("output_dir", type=Path)
    a = p.parse_args()
    sys.path.insert(0, str(a.model_dir.resolve()))
    from model import load

    torch.set_num_threads(4)
    torch.manual_seed(194)
    model = load(str(a.model_dir / "model.pt"), "cpu")
    samples = torch.randn(2, 16000) * .1
    with torch.no_grad():
        expected = model(samples)
        indices = torch.arange(100)[:, None] * 160 + torch.arange(400)[None, :] + 56
        model.front.register_buffer("sample_indices", indices.flatten(), persistent=False)
        model.front.forward = types.MethodType(exportable_front, model.front)
        torch.testing.assert_close(model(samples), expected, rtol=1e-5, atol=1e-6)
    a.output_dir.mkdir(parents=True, exist_ok=True)
    fp32 = a.output_dir / "fingerprint-fp32.onnx"
    torch.onnx.export(model, samples, str(fp32), opset_version=17, dynamo=False,
                      input_names=["audio"], output_names=["embedding"],
                      dynamic_axes={"audio": {0: "batch"}, "embedding": {0: "batch"}})
    quantize_dynamic(fp32, a.output_dir / "fingerprint-int8.onnx", weight_type=QuantType.QInt8,
                     op_types_to_quantize=["MatMul"], extra_options={"MatMulConstBOnly": True})


if __name__ == "__main__":
    main()
