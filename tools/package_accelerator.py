"""Build the Windows x64 OpenSync accelerator release asset."""
import argparse
import hashlib
from pathlib import Path
import zipfile


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("pilot", type=Path)
    p.add_argument("runner", type=Path)
    p.add_argument("apache_license", type=Path)
    p.add_argument("output", type=Path)
    a = p.parse_args()
    ort = a.pilot / "dml-sdk"
    dml = a.pilot / "directml"
    x64 = ort / "runtimes/win-x64/native"
    files = {
        "opensync-neural.exe": a.runner,
        "fingerprint.onnx": a.pilot / "fingerprint-fp32.onnx",
        "onnxruntime.dll": x64 / "onnxruntime.dll",
        "onnxruntime_providers_shared.dll": x64 / "onnxruntime_providers_shared.dll",
        "DirectML.dll": dml / "bin/x64-win/DirectML.dll",
        "licenses/LAION-Apache-2.0.txt": a.apache_license,
        "licenses/ONNXRuntime-LICENSE.txt": ort / "LICENSE",
        "licenses/ONNXRuntime-ThirdPartyNotices.txt": ort / "ThirdPartyNotices.txt",
        "licenses/DirectML-LICENSE.txt": dml / "LICENSE.txt",
        "licenses/DirectML-LICENSE-CODE.txt": dml / "LICENSE-CODE.txt",
        "licenses/DirectML-ThirdPartyNotices.txt": dml / "ThirdPartyNotices.txt",
        "licenses/OpenSync-LICENSE": Path(__file__).resolve().parents[1] / "LICENSE",
    }
    with zipfile.ZipFile(a.output, "x", zipfile.ZIP_DEFLATED, compresslevel=3) as z:
        for name, path in sorted(files.items()):
            z.write(path, name)
        z.writestr("licenses/NOTICE.txt",
                   "OpenSync optional Windows accelerator.\n"
                   "LAION Neural Audio Fingerprint, converted from the original PyTorch checkpoint "
                   "to ONNX by OpenSync. Apache-2.0.\n"
                   "https://huggingface.co/laion/neural-audio-fingerprint\n"
                   "ONNX Runtime DirectML 1.23.0 and Microsoft DirectML 1.15.4. "
                   "See the included license terms and notices.\n")
    digest = hashlib.sha256()
    with a.output.open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            digest.update(chunk)
    print(f"{digest.hexdigest()} {a.output.stat().st_size}")


if __name__ == "__main__":
    main()
