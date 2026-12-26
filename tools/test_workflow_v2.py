"""Exercise the actual frontend in isolated Chromium with an in-memory Wails bridge."""
from pathlib import Path
import tempfile
from playwright.sync_api import sync_playwright

root = Path(__file__).resolve().parents[1] / "desktop/frontend"
out = Path(tempfile.gettempdir()) / "opensync-v2-test"
out.mkdir(exist_ok=True)
bridge = """
window.paths = [];
window.defaults = {mode:"clips", analysis:{}, resources:{workers:0,memoryMiB:4096,background:"balanced",decodeWorkers:2,thumbnailWorkers:1,maxVideoFeeds:4}, layout:{position:"right",rows:4,columns:0}, shortcuts:{}};
window.cfg=structuredClone(defaults);
window.go={main:{App:{
 GetSettings:async()=>structuredClone(cfg), DefaultSettings:async()=>structuredClone(defaults),
 UpdateSettings:async c=>{window.cfg=c}, StartSync:async()=>window.started=true,
 SelectedInputs:async()=>paths, RemoveInput:async p=>paths=paths.filter(v=>v!==p),
 SelectInputs:async()=>paths=["D:/Camera A/C0001.mov","D:/Camera B/C0002.mp4","D:/Sound/Master.wav"],
 Status:async()=>({inputs:paths.length,events:[],stage:"Ready",visualization:{cacheBytes:0,active:0},running:!!window.started}),
}}};
"""

with sync_playwright() as pw:
    browser = pw.chromium.launch(channel="chrome",headless=True)
    page = browser.new_page(viewport={"width":1440,"height":900})
    page.set_default_timeout(3500)
    errors = []
    page.on("pageerror",lambda e: errors.append(str(e)))
    page.add_init_script(bridge)
    def serve(route):
        path = (root / route.request.url.split("test.local/")[1].split("?")[0]).resolve()
        if path.is_relative_to(root) and path.is_file():
            route.fulfill(path=path)
        else:
            route.abort()
    page.route("http://test.local/**",serve)
    def snap(name):
        page.screenshot(path=out/(name+".png"))
    try:
        page.goto("http://test.local/index.html?test=1")
        page.wait_for_selector("#sourceBoard")
        assert page.evaluate("new Set([...document.querySelectorAll('[id]')].map(e=>e.id)).size===document.querySelectorAll('[id]').length")
        snap("sources")
        page.click("#add")
        page.wait_for_selector("#inputList button")
        page.fill("#filterInputs","C0002")
        page.click("#inputList button")
        page.wait_for_function("paths.length===2")
        page.fill("#filterInputs","")
        page.click('[data-step="sync"]')
        page.click('button:has-text("Continuous event") >> nth=0')
        snap("guide")
        page.click("#syncSetupForm button:has-text('Apply settings')")
        page.wait_for_function("cfg.mode==='chronological'")
        page.click("#syncSettings")
        page.click("#categories button:has-text('Verification')")
        snap("settings")
        page.fill("#settingsSearch","waveform")
        page.fill("[name=minWave]","0.315")
        page.click("#settingsForm button[type=submit]")
        page.wait_for_function("cfg.analysis.verification.minWave===0.315")
        page.click("#syncSetup")
        assert page.locator("#questions button[aria-pressed=true]:has-text('Keep my values')").count()==1
        page.set_viewport_size({"width":1000,"height":640})
        snap("small")
        page.click("#closeSyncSetup")
        page.click("#settingsButton")
        page.click("#categories button:has-text('Keyboard')")
        assert page.locator("#shortcutSettings input:visible").count()>4
        page.click("#closeSettings")
        page.evaluate("""() => window.opensyncTest.setProject({path:'test.opensync',name:'Test',generation:1,fps:25,duration:60,tracks:[],clips:[],graph:{}})""")
        page.wait_for_selector('[data-step=review][aria-current]')
        for stage in ["review","history","export"]:
            page.click("[data-step="+stage+"]")
            snap(stage)
            print(stage, page.locator(".commands:visible").evaluate("e=>e.scrollWidth-e.clientWidth"))
        page.click("#exportSettings")
        page.click("#categories button:has-text('Audio drift')")
        page.uncheck("[name=correctDrift]")
        page.click("#settingsForm button[type=submit]")
        page.wait_for_function("cfg.useOriginalAudio && cfg.analysis.verification.minWave===0.315")
        page.click("[data-step=sync]")
        page.click("#syncSetup")
        page.click("#applyRun")
        page.wait_for_selector("#cancel")
        assert page.evaluate("cfg.analysis.verification.minWave===0.315")
        assert not errors,errors
        print("PASS",out)
    except Exception:
        snap("error")
        print(errors, page.locator("#status").inner_text(),page.evaluate("[...document.querySelectorAll(':invalid')].map(e=>[e.name,e.value,e.validationMessage])"))
        raise
    finally:
        browser.close()
