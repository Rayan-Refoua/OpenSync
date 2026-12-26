"""Close OpenSync, replace its local Windows release package, build, and launch it."""
import argparse
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import sys
import zipfile

ROOT = Path(__file__).resolve().parents[1]
RELEASE_DIR = ROOT / "release"
PACKAGE_NAME = "OpenSync-0.2.1-preview.2-windows-x64"
PROCESS_IMAGES = (
    "opensync.exe",
    "opensync-cli.exe",
    "opensync-dev.exe",
    "opensync-audio-refinement.exe",
    "opensync-project-loader.exe",
)


def close_instances() -> None:
    for image in PROCESS_IMAGES:
        result = subprocess.run(
            ["taskkill", "/F", "/T", "/IM", image],
            capture_output=True,
            text=True,
            check=False,
        )
        if result.returncode and "not found" not in (result.stdout + result.stderr).lower():
            raise RuntimeError(f"Could not close {image}: {(result.stderr or result.stdout).strip()}")


def remove_readonly(function, path, _error) -> None:
    os.chmod(path, stat.S_IWRITE)
    function(path)


def remove_local_release(path: Path, release_root: Path) -> None:
    resolved = path.resolve()
    if resolved.parent != release_root:
        raise RuntimeError(f"Refusing to remove a path outside the release directory: {path}")
    if path.is_dir() and not path.is_symlink():
        shutil.rmtree(path, onerror=remove_readonly)
    elif path.is_file():
        os.chmod(path, stat.S_IWRITE)
        path.unlink()
    else:
        raise RuntimeError(f"Unexpected release output type: {path}")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--project", type=Path, help="open this saved .opensync project after the build")
    parser.add_argument("--local", action="store_true", help="replace the double-click build and skip ZIP packaging")
    parser.add_argument("--debug-ui", action="store_true", help="open WebView2 DevTools in the same GUI build")
    parser.add_argument("--build-only", action="store_true", help="build without launching the GUI")
    parser.add_argument("--external-media-tools", action="store_true", help="package the app and CLI without redistributing FFmpeg binaries")
    parser.add_argument("--output-dir", type=Path, help="parent directory for builds (launcher default: R:/OpenSync-Builds, fallback: release/launcher)")
    parser.add_argument("--keep-old", action="store_true", help="keep previous builds and use a numbered directory")
    args = parser.parse_args()
    if os.name != "nt":
        parser.error("this workflow builds and launches the Windows desktop app")
    if args.project and not args.project.is_file():
        parser.error("--project must name an existing .opensync project file")

    legacy = RELEASE_DIR / "launcher"
    default = Path("R:/OpenSync-Builds") if Path("R:/").is_dir() else legacy
    requested = args.output_dir or (default if args.local else RELEASE_DIR)
    release_root = requested.absolute()
    if release_root.resolve() != release_root or release_root == release_root.parent:
        parser.error("Choose a dedicated build directory without redirects")
    release_root.mkdir(parents=True, exist_ok=True)
    output = release_root / PACKAGE_NAME
    if args.keep_old:
        number = 1
        while output.exists() or output.with_suffix(output.suffix + ".zip").exists():
            number += 1
            output = release_root / PACKAGE_NAME.replace("-windows-x64", f"-build{number}-windows-x64")

    powershell = shutil.which("pwsh") or shutil.which("powershell")
    if not powershell:
        raise RuntimeError("PowerShell is required for the Windows release build")
    close_instances()
    if not args.keep_old:
        roots = [release_root]
        if args.local and not args.output_dir and legacy != release_root:
            roots.append(legacy)
        for folder in roots:
            if not folder.exists():
                continue
            if folder.resolve() != folder:
                raise RuntimeError(f"Redirected build directory: {folder}")
            for item in folder.iterdir():
                if not re.fullmatch(r"OpenSync-\d[\w.-]*-windows-x64(?:\.zip)?", item.name):
                    continue
                if item.is_dir() and not (item / "opensync.exe").is_file():
                    continue
                if item.is_file() and not item.name.endswith(".zip"):
                    continue
                print(f"Removing previous build: {item}", flush=True)
                remove_local_release(item, folder)
    if output.exists():
        raise RuntimeError(f"Output already exists: {output}")
    subprocess.run(
        [
            powershell,
            "-NoProfile",
            "-ExecutionPolicy",
            "Bypass",
            "-File",
            str(ROOT / "tools" / "build_desktop_windows.ps1"),
            "-Output",
            str(output),
            *(["-ExternalMediaTools"] if args.external_media_tools else []),
        ],
        cwd=ROOT,
        check=True,
    )

    executable = output / "opensync.exe"
    if not executable.is_file():
        raise RuntimeError(f"Build completed without the desktop executable: {executable}")
    if not args.local:
        archive_path = release_root / f"{output.name}.zip"
        with zipfile.ZipFile(
            archive_path, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=3, allowZip64=True
        ) as package_zip:
            for package_file in sorted(output.rglob("*")):
                if package_file.is_file():
                    package_zip.write(package_file, package_file.relative_to(release_root))
        print(f"Built package: {archive_path}", flush=True)
    if args.build_only:
        print(f"Built OpenSync: {executable}", flush=True)
        return
    command = [str(executable)]
    if args.debug_ui:
        command.append("--debug-ui")
    if args.project:
        command.append(str(args.project.resolve()))
    subprocess.Popen(command, cwd=output)
    print(f"Built and launched OpenSync: {executable}", flush=True)


if __name__ == "__main__":
    try:
        main()
    except (OSError, RuntimeError, subprocess.CalledProcessError) as exc:
        print(f"Build failed: {exc}", file=sys.stderr)
        sys.exit(1)
