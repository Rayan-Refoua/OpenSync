"""Capture the real OpenSync frontend using generated, public-safe media."""

import argparse
import json
import math
import os
import random
import subprocess as sp
import tempfile
import time
import wave
from array import array
from pathlib import Path

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[1]
OUT = Path(os.environ.get("OPENSYNC_SCREENSHOTS", ROOT / "assets" / "screenshots"))


def run(*args):
    sp.run([str(x) for x in args], cwd=ROOT, check=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--site", action="store_true", help="use the concert artwork and capture the website tour")
    parser.add_argument("--guide", action="store_true", help="capture the illustrated workflow guide")
    args = parser.parse_args()
    site = ROOT / "docs" / "public" / "studio"
    output = ROOT / "docs" / "public" / "guide" if args.guide else site if args.site else OUT
    output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="opensync-screenshots-") as tmp:
        work = Path(tmp)
        audio = work / "master.wav"
        rng = random.Random(42)
        with wave.open(str(audio), "wb") as f:
            f.setparams((1, 2, 16000, 0, "NONE", "not compressed"))
            samples = array(
                "h",
                (
                    int(
                        18000
                        * (0.25 + 0.6 * math.sin(t / 8400) ** 2)
                        * (
                            0.4 * rng.uniform(-1, 1)
                            + 0.6 * math.sin(t * (0.025 + 0.01 * math.sin(t / 9500)))
                        )
                    )
                    for t in range(16000 * 54)
                ),
            )
            f.writeframes(samples.tobytes())
        manifest = []
        specs = [
            ("Camera A", "A001.mp4", 0, 40, "testsrc2"),
            ("Camera B", "B001.mp4", 4, 22, "smptebars"),
            ("Camera B", "B002.mp4", 28, 20, "testsrc2"),
            ("Camera C", "C001.mp4", 9, 26, "testsrc"),
            ("Recorder", "Field recorder.wav", 0, 54, None),
        ]
        for folder, name, start, duration, pattern in specs:
            path = work / folder / name
            path.parent.mkdir(exist_ok=True)
            if pattern:
                picture = ["-f", "lavfi", "-i", f"{pattern}=size=480x270:rate=25"]
                if args.site or args.guide:
                    # Each camera uses a different strip of the generated concert scene.
                    top = {"Camera A": 415, "Camera B": 4, "Camera C": 857}[folder]
                    picture = ["-loop", "1", "-i", site / "session.webp"]
                run(
                    "ffmpeg", "-v", "error", "-y", *picture,
                    "-ss",
                    start,
                    "-i",
                    audio,
                    "-t",
                    duration,
                    *(["-vf", f"crop=704:396:274:{top},scale=640:360"] if args.site or args.guide else []),
                    "-c:v",
                    "libx264",
                    "-preset",
                    "ultrafast",
                    "-pix_fmt",
                    "yuv420p",
                    "-c:a",
                    "aac",
                    path,
                )
            else:
                run(
                    "ffmpeg",
                    "-v",
                    "error",
                    "-y",
                    "-ss",
                    start,
                    "-i",
                    audio,
                    "-t",
                    duration,
                    path,
                )
            probe = json.loads(
                sp.check_output(
                    [
                        "ffprobe",
                        "-v",
                        "error",
                        "-show_streams",
                        "-of",
                        "json",
                        str(path),
                    ]
                )
            )
            manifest.append(
                dict(
                    path=str(path),
                    duration=duration,
                    video=[s for s in probe["streams"] if s["codec_type"] == "video"],
                    audio=[s for s in probe["streams"] if s["codec_type"] == "audio"],
                )
            )
        (work / "manifest.json").write_text(json.dumps({"files": manifest}))
        exe = work / "preview.exe"
        run("go", "build", "-o", exe, "./tools/desktop-preview")
        source = ["-manifest", str(work / "manifest.json")]
        if args.guide:
            cli = work / "opensync-cli.exe"
            run("go", "build", "-o", cli, "./cmd/opensync")
            run(cli, "sync", "--files", *(f["path"] for f in manifest),
                "--reference", manifest[-1]["path"], "--mode", "chronological",
                "--output", work / "Concert")
            source = ["-project", str(work / "Concert" / "OpenSync.opensync")]
        address_file = work / "address.txt"
        proc = sp.Popen(
            [str(exe), *source],
            cwd=ROOT,
            env=dict(os.environ, OPENSYNC_PREVIEW_ADDRESS=str(address_file)),
            stdout=sp.DEVNULL,
        )
        try:
            for _ in range(100):
                if address_file.exists():
                    break
                time.sleep(0.1)
            address = address_file.read_text()
            with sync_playwright() as pw:
                browser = pw.chromium.launch(channel="msedge", headless=True)
                page = browser.new_page(
                    viewport={"width": 1800, "height": 1000}, device_scale_factor=1
                )
                page.on("pageerror", lambda e: print("Page error:", e))
                page.goto(address + "/?test")
                page.wait_for_function("window.opensyncTest !== undefined")
                if args.guide:
                    from guide_captures import capture_guide
                    capture_guide(page, output)
                    browser.close()
                    return
                page.evaluate(
                    """async (specs) => {
                    const p=await (await fetch('/test/project')).json();
                    p.name='Demo session · generated media'; p.path='Demo.opensync'; p.duration=54;
                    p.tracks=[{id:'a',kind:'video',name:'Camera A',clips:[0]},{id:'b',kind:'video',name:'Camera B',clips:[1,2]},{id:'c',kind:'video',name:'Camera C',clips:[3]},{id:'d',kind:'audio',name:'Field recorder',clips:[4]}];
                    p.clips.forEach((c,i)=>{const a=specs[i][2];c.start=a;c.end=a+c.duration;c.mapping=[[0,a],[c.duration,c.end]];c.track=[0,1,1,2,3][i];c.state='provisional';c.status='provisional_demo_placement';});
                    p.manualCandidates=[{id:'demo-a',reference:0,query:1,shift:4,status:'corroboration_required',canAccept:false},{id:'demo-b',reference:0,query:3,shift:9,status:'competing_event_reference_coverage',canAccept:true}];p.clips[1].reviewCount=1;p.clips[3].reviewCount=1;
                    const config={mode:'chronological',resources:{memoryMiB:4096,workers:0,background:'balanced',decodeWorkers:2,thumbnailWorkers:1,maxVideoFeeds:4},shortcuts:{},layout:{position:'right',rows:3,columns:1},analysis:{}};
                    const status={events:[],stage:'Demo project',detail:'Generated media · illustrative placements',inputs:5,running:false,generation:p.generation,visualization:{cacheBytes:0,active:0}};
                    window.go={main:{App:{GetSettings:async()=>config,DefaultSettings:async()=>config,Status:async()=>status,GetProject:async()=>p}}};
                    opensyncTest.setProject(p);opensyncTest.inspect(p.clips[1]);opensyncTest.seek(14,false);
                }""",
                    specs,
                )
                page.wait_for_timeout(4500)
                page.screenshot(path=str(output / "timeline.jpg"), type="jpeg", quality=92)
                page.locator("[data-step=sync]").click()
                page.locator("#syncSetup").click()
                page.wait_for_timeout(300)
                page.screenshot(
                    path=str(output / "synchronization-setup.jpg"), type="jpeg", quality=92
                )
                page.locator("#closeSyncSetup").click()
                page.locator("[data-step=review]").click()
                page.locator("#openMatchReview").click()
                page.wait_for_timeout(5000)
                page.screenshot(
                    path=str(output / "match-review.jpg"), type="jpeg", quality=92
                )
                page.locator("#matchReviewDialog").evaluate(
                    "(e)=>e.close()"
                ) if page.locator("#matchReviewDialog").count() else page.evaluate(
                    'document.querySelector("dialog[open]").close()'
                )
                page.locator("[data-step=export]").click()
                page.locator("#exportSettings").click()
                page.wait_for_timeout(300)
                page.screenshot(
                    path=str(output / "export-options.jpg"), type="jpeg", quality=92
                )
                browser.close()
            if args.site:
                for name in ("timeline", "match-review", "export-options", "synchronization-setup"):
                    capture = output / (name + ".jpg")
                    run("ffmpeg", "-loglevel", "error", "-y", "-i", capture,
                        "-c:v", "libwebp", "-q:v", 94, capture.with_suffix(".webp"))
                    capture.unlink()
        finally:
            proc.terminate()
            proc.wait(timeout=10)


if __name__ == "__main__":
    main()
