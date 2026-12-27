"""Verify the built VitePress site and regenerate OpenSync's social and fallback images."""
import argparse
import contextlib
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import subprocess
import tempfile
import threading
from urllib.parse import urlsplit

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[1]
DIST = ROOT / "docs/.vitepress/dist"
ART = ROOT / "docs/public/studio"
OUT = Path(tempfile.gettempdir()) / "opensync-web-check"


class Site(SimpleHTTPRequestHandler):
    def translate_path(self, path):
        relative = urlsplit(path).path.removeprefix("/OpenSync/")
        target = (DIST / relative).resolve()
        return str(target if target.is_relative_to(DIST) else DIST / "missing")

    def log_message(self, *_):
        pass


@contextlib.contextmanager
def local_site():
    with ThreadingHTTPServer(("127.0.0.1", 0), Site) as server:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        try:
            yield f"http://127.0.0.1:{server.server_port}/OpenSync/"
        finally:
            server.shutdown()


def capture(page):
    page.set_viewport_size({"width": 1200, "height": 630})
    page.wait_for_timeout(350)
    page.screenshot(path=ART / "share.jpg", quality=94)
    page.set_viewport_size({"width": 2300, "height": 1300})
    style = page.add_style_tag(content="""
        html, body, .studio, .intro { background: transparent !important }
        body * {visibility:hidden !important}
        .studio canvas {visibility:visible !important;filter:none !important}
        .stage::before,.stage::after {display:none}
        .studio .drawing {width:1500px;position:fixed;left:50%;top:50%}
    """)
    page.wait_for_timeout(400)
    page.locator(".drawing canvas").screenshot(path=OUT / "render.png", omit_background=True)
    style.evaluate("e=>e.remove()")
    subprocess.run(["ffmpeg","-v","error","-y","-i",OUT / "render.png",
                    "-c:v","libwebp","-q:v","94",ART / "tracks.webp"],check=True)


def check(url, refresh):
    errors = []
    with sync_playwright() as pw:
        browser = pw.chromium.launch(channel="chrome", args=["--enable-unsafe-swiftshader"])
        page = browser.new_page(reduced_motion="reduce")
        page.set_default_timeout(6500)
        page.on("pageerror", lambda e: errors.append(str(e)))
        page.on("console",lambda msg: print(msg.text[:240]) if msg.type in ("warning","error") else None)
        page.on("response", lambda r: errors.append(r.url) if r.status >= 400 and not refresh else None)
        page.goto(url)
        page.wait_for_timeout(900)
        print("WebGL", page.locator(".drawing.ready").count(), errors)
        if refresh:
            page.wait_for_selector(".drawing.ready")
            capture(page)
        for width, height in [(1440,940),(1024,768),(390,844),(320,667)]:
            page.set_viewport_size({"width":width,"height":height})
            page.wait_for_timeout(300)
            page.screenshot(path=OUT / f"home-{width}.jpg",quality=92)
            if width in (1440,390):
                page.evaluate("document.querySelectorAll('img').forEach(el=>el.loading='eager')")
                page.wait_for_timeout(300)
                page.screenshot(path=OUT / f"all-{width}.jpg",full_page=True,quality=88)
            assert page.evaluate("document.body.scrollWidth <= innerWidth")
        page.set_viewport_size({"width":1360,"height":900})
        page.locator(".replay").click()
        page.wait_for_selector(".replay:enabled")
        for item in page.locator(".tourHead .switcher button").all():
            item.click()
            page.locator(".frame img").evaluate("img=>img.decode()")
            page.locator(".zoom").click()
            assert page.locator("dialog").is_visible()
            page.keyboard.press("Escape")
        for item in page.locator(".hardware button").all():
            item.click()
            assert item.get_attribute("aria-pressed") == "true"
        page.locator("#elapsed").press("End")
        assert "144 ms late" in page.locator(".driftDemo output").inner_text()
        page.get_by_role("button", name="Corrected", exact=True).click()
        assert "Aligned" in page.locator(".driftDemo output").inner_text()
        assert json.loads(page.locator('script[type="application/ld+json"]').text_content())["name"]=="OpenSync"
        for link in page.locator(".studio a").evaluate_all("els=>els.map(e=>e.getAttribute('href'))"):
            if link.startswith("#"):
                assert page.locator(link).count()==1,link
            elif link.startswith("/OpenSync/"):
                assert page.request.get(url + link[10:]).ok,link
        page.locator('nav a[href*="workflow"]').click()
        page.wait_for_selector(".vp-doc h1")
        print("Guide", page.title())
        static = browser.new_page(java_script_enabled=False)
        static.goto(url)
        assert static.locator("h1").is_visible()
        assert static.locator("table tr").count()==7
        assert static.locator(".poster").evaluate("e=>e.naturalWidth") or refresh
        static.screenshot(path=OUT / "fallback.jpg")
        browser.close()
    assert not errors,errors


if __name__ == "__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--capture",action="store_true")
    parser.add_argument("--live",action="store_true")
    args=parser.parse_args()
    OUT.mkdir(exist_ok=True)
    with local_site() as local:
        check("https://rayan-refoua.github.io/OpenSync/" if args.live else local, args.capture)
    print("PASS", OUT)
