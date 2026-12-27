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


def check_guide(page):
    page.wait_for_selector(".vp-doc h1")
    page.evaluate("document.querySelectorAll('figure img').forEach(img=>img.loading='eager')")
    page.wait_for_function("Array.from(document.querySelectorAll('figure img')).every(img=>img.naturalWidth>0)")
    figures = page.locator("figure.guide-shot")
    assert figures.count() >= 29
    assert figures.evaluate_all("els=>els.every(f=>f.querySelector('img').alt && f.querySelector('img').src===f.querySelector('a').href)")
    assert page.evaluate("Array.from(document.querySelectorAll('.vp-doc a[href^=\"#\"]')).every(a=>document.getElementById(a.hash.slice(1)))")
    for section in ("sources","synchronize","review","revisions","export","drift"):
        assert page.locator("#"+section).count()==1,section
    for width in [1440,390,320]:
        page.set_viewport_size({"width":width,"height":920})
        page.wait_for_timeout(300)
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth"),width
        assert page.evaluate("Array.from(document.querySelectorAll('figure img')).every(img=>img.getBoundingClientRect().right<=innerWidth+1)")
        page.screenshot(path=OUT / f"guide-{width}.jpg",quality=88)
    page.set_viewport_size({"width":1440,"height":950})
    for section in ("synchronize","review","export"):
        page.locator("#"+section).evaluate("e=>e.scrollIntoView({block:'start'})")
        page.wait_for_timeout(250)
        page.screenshot(path=OUT / ("guide-"+section+".jpg"),quality=89)
    with page.expect_popup() as popup:
        page.locator('figure.guide-shot a[href$="review.webp"]').click()
    enlarged = popup.value
    enlarged.wait_for_load_state()
    assert enlarged.locator("img").evaluate("img=>img.naturalWidth") >= 1400
    enlarged.close()
    print("Guide screenshots", figures.count())


def check_motion(browser, url, errors):
    page = browser.new_page(viewport={"width":1440,"height":920}, reduced_motion="no-preference")
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.set_default_timeout(6000)
    page.goto(url)
    headers = page.locator("#compare thead a")
    assert headers.count() == 2
    for link in headers.all():
        assert "nofollow" not in (link.get_attribute("rel") or "")
        link.locator("img").evaluate("img=>img.decode()")
    page.locator("#compare thead").screenshot(path=OUT / "compare.jpg")
    grid = page.locator(".engineGrid")
    diagrams = grid.locator("article svg")
    page.evaluate("document.documentElement.style.scrollBehavior='auto'")
    grid.evaluate("e=>e.scrollIntoView({block:'center'})")
    page.wait_for_selector(".engineGrid article svg.visible")
    assert diagrams.evaluate_all("els=>els.every(e=>e.getAnimations({subtree:true}).some(a=>a.playState==='running'))")
    for t in (550, 2100, 3600, 5100):
        grid.evaluate("(e,t)=>e.getAnimations({subtree:true}).forEach(a=>a.currentTime=t)",t)
        page.wait_for_timeout(90)
        grid.screenshot(path=OUT / f"engine-{t}.jpg",quality=95)
    monitor = page.locator(".monitorShot")
    monitor.scroll_into_view_if_needed()
    monitor.locator("img").first.evaluate("img=>img.decode()")
    monitor.locator('button[aria-label="Pause"]').click()
    monitor.locator("input").fill("3.9")
    monitor.locator(".transportButton").click()
    page.wait_for_selector(".monitorShot .refill")
    assert monitor.locator(".feed").count()==3
    page.wait_for_selector(".monitorShot .refill",state="detached")
    monitor.locator(".transportButton").click()
    monitor.screenshot(path=OUT / "monitor.jpg")
    monitor.locator(".fullTimeline").click()
    assert page.locator("dialog").is_visible()
    page.keyboard.press("Escape")
    art = page.locator("#contribute .artwork")
    art.scroll_into_view_if_needed()
    art.locator("canvas").wait_for(state="visible")
    page.wait_for_timeout(650)
    art.locator("button").click()
    art.screenshot(path=OUT / "contribute.jpg")
    page.locator("#contribute").screenshot(path=OUT / "join.jpg")
    assert page.locator("#contribute a[href*='issues/new']").count()==3
    art.locator("button").click()
    page.set_viewport_size({"width":390,"height":844})
    art.scroll_into_view_if_needed()
    page.wait_for_timeout(300)
    assert page.evaluate("document.body.scrollWidth <= innerWidth")
    page.locator("#contribute").screenshot(path=OUT / "join-mobile.jpg")
    page.set_viewport_size({"width":1440,"height":920})
    rack = page.locator(".rack")
    rack.scroll_into_view_if_needed()
    page.wait_for_timeout(600)
    assert rack.locator(".core").count()==16
    for mode in range(3):
        page.locator(".hardware .switcher button").nth(mode).click()
        assert rack.locator(".read").count()==(1 if mode==0 else 2)
    rack.locator("select").select_option("32")
    assert rack.locator(".core").count()==32
    rack.screenshot(path=OUT / "rack.jpg")
    rack.locator("button").click()
    assert rack.evaluate("e=>e.getAnimations({subtree:true}).every(a=>a.playState!=='running')")
    rack.locator("button").click()
    page.set_viewport_size({"width":390,"height":920})
    rack.screenshot(path=OUT / "rack-mobile.jpg")
    assert rack.evaluate("e=>e.scrollWidth<=e.clientWidth")
    page.set_viewport_size({"width":1440,"height":920})
    grid.evaluate("e=>e.scrollIntoView({block:'center'})")
    page.wait_for_selector(".engineGrid article svg.visible")
    toggle = grid.locator(".motionToggle")
    toggle.click()
    page.wait_for_timeout(120)
    assert "Resume" in toggle.inner_text()
    assert grid.evaluate("e=>e.getAnimations({subtree:true}).filter(a=>a instanceof CSSAnimation).every(a=>a.playState!=='running')")
    toggle.click()
    assert diagrams.evaluate_all("els=>els.every(e=>e.getAnimations({subtree:true}).some(a=>a.playState==='running'))")
    page.evaluate("window.scrollTo(0,0)")
    page.wait_for_selector(".engineGrid article svg.visible",state="detached")
    assert grid.evaluate("e=>e.getAnimations({subtree:true}).filter(a=>a instanceof CSSAnimation).every(a=>a.playState!=='running')")
    page.set_viewport_size({"width":390,"height":844})
    diagrams.nth(1).evaluate("e=>e.scrollIntoView({block:'center'})")
    page.wait_for_selector(".signals.visible")
    page.wait_for_timeout(800)
    assert page.evaluate("document.body.scrollWidth <= innerWidth")
    page.screenshot(path=OUT / "engine-mobile.jpg",quality=94)
    page.emulate_media(reduced_motion="reduce")
    assert not toggle.is_visible()
    assert grid.evaluate("e=>e.getAnimations({subtree:true}).every(a=>!(a instanceof CSSAnimation))")
    page.close()
    print("Engine diagrams: entrance, pause, offscreen and reduced motion passed")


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
            page.locator(".tour .frame img").evaluate("img=>img.decode()")
            page.locator(".zoom").click()
            assert page.locator("dialog").is_visible()
            page.keyboard.press("Escape")
        for item in page.locator(".hardware .switcher button").all():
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
        check_guide(page)
        print("Guide", page.title())
        static = browser.new_page(java_script_enabled=False)
        static.goto(url)
        assert static.locator("h1").is_visible()
        static.locator("#contribute img").scroll_into_view_if_needed()
        assert static.locator("#contribute img").evaluate("img=>img.decode().then(()=>img.naturalWidth>0)")
        assert static.locator(".engineGrid article svg").count() == 3
        assert static.locator(".spec").evaluate("el=>getComputedStyle(el).opacity==='1'")
        assert not static.locator(".motionToggle").is_visible()
        assert static.locator("table tr").count()==7
        assert static.locator(".poster").evaluate("e=>e.naturalWidth") or refresh
        static.screenshot(path=OUT / "fallback.jpg")
        check_motion(browser, url, errors)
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
