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
 GetProject:async()=>structuredClone(window.draft), Status:async()=>({generation:window.draft?.generation,inputs:paths.length,events:[],stage:"Ready",visualization:{cacheBytes:0,active:0},running:!!window.started}),
}}};
"""


def review_checks(page, snap):
    page.set_viewport_size({"width":1000,"height":640})
    page.route("**/media/review-audio**",lambda r:r.fulfill(body=bytes(4*48000*2*4),content_type="application/octet-stream"))
    page.evaluate("""() => {
      const clips=["Master.wav","Guest.wav","Alternative.wav"].map((name,i)=>({
        index:i,id:"clip"+i,track:i,name,duration:90,start:0,end:90,rate:1,
        status:"supported",state:"supported",metadata:{},mapping:[[0,0],[90,90]]}));
      draft={path:"review.opensync",name:"Review",generation:13,duration:90,fps:25,
        tracks:clips.map((c,i)=>({name:c.name,id:c.id,kind:"audio",clips:[i]})), clips,graph:{},
        manualCandidates:[
          {id:"one",shift:4,reference:0,query:1,status:"corroboration_required",canAccept:false,
           timingAudit:{passes:true,supported_windows:4,maximum_residual_seconds:.006}},
          {id:"two",shift:9,reference:2,query:1,status:"competing_event_reference_coverage",canAccept:true},
          {id:"three",shift:-1,reference:0,query:2,auditOnly:true}]};
      window.saves=0;
      const decisions={};
      go.main.App.StageMatchReview=async (kind,id)=>{
        if(kind==="undo") delete decisions[Object.keys(decisions).pop()];
        else decisions[id]=kind==="accept_candidate"?"confirmed":"rejected";
        return {candidates:draft.manualCandidates.filter(c=>!decisions[c.id]),decisions:{...decisions},pending:Object.keys(decisions).length};
      };
      go.main.App.SaveMatchReview=async()=>{if(!saves++)throw Error("Disk full");return null};
    }""")
    page.wait_for_function("opensyncTest.state.generation===13")
    page.click("#openMatchReview")
    page.wait_for_selector("#matchPlay:enabled")
    assert "6.0 ms" in page.inner_text("#mrMetrics")
    assert "Confirm" in page.inner_text("#matchAccept")
    snap("match-small")
    assert page.evaluate("""() => ["#matchReviewDialog",".matchComparison",".mrTransport"].every(s=>{
      const e=document.querySelector(s);return e.scrollWidth<=e.clientWidth+1 && e.getBoundingClientRect().bottom<=innerHeight})""")
    page.fill("#mrSearch","fx")
    assert page.is_disabled("#matchAccept")
    page.fill("#mrSearch","guest master")
    assert page.locator("[data-candidate]").count()==1
    page.locator("#matchPosition").evaluate("e=>{ e.value='12';e.dispatchEvent(new Event('change')) }")
    page.click("#mrOffsets button")
    assert page.input_value("#matchPosition")=="12"
    assert "Place" in page.inner_text("#matchAccept")
    page.click("[data-filter=audit]")
    assert page.is_disabled("#matchAccept") and page.is_disabled("#matchRejectNext")
    page.click("[data-filter=pending]")
    page.click("[data-candidate=one]")
    page.wait_for_selector("#matchPlay:enabled")
    for key in ["r","s","w","Space","Space","f"]:
        page.keyboard.press(key)
    page.wait_for_selector("[data-candidate=two][aria-current=true]")
    page.keyboard.press("x")
    page.wait_for_selector("#matchReviewDialog.mrNoPair")
    page.keyboard.press("Control+z")
    page.wait_for_selector("[data-candidate=two][aria-current=true]")
    assert page.evaluate("saves===0")
    page.click("#closeMatchReview")
    page.wait_for_selector("#mrNotice")
    assert "Disk full" in page.inner_text("#mrNotice") and page.is_enabled("#matchUndo")
    page.click("#closeMatchReview")
    page.wait_for_selector("#matchReviewDialog",state="hidden")
    assert page.evaluate("saves===2")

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
        assert page.is_checked("#liveTimeline")
        snap("sources")
        page.uncheck("#liveTimeline")
        page.wait_for_function("cfg.disableLiveTimeline===true")
        page.click("#add")
        page.wait_for_selector("#inputList button")
        page.fill("#filterInputs","C0002")
        page.click("#inputList button")
        page.wait_for_function("paths.length===2")
        page.fill("#filterInputs","")
        page.click('[data-step="sync"]')
        page.click('button:has-text("Continuous event") >> nth=0')
        assert not page.is_checked("[name=previewTimeline]")
        page.check("[name=previewTimeline]")
        snap("guide")
        page.click("#syncSetupForm button:has-text('Apply settings')")
        page.wait_for_function("cfg.mode==='chronological' && !cfg.disableLiveTimeline")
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
        page.evaluate("""() => {
          const clip={index:0,id:"one",track:0,name:"CAM 01",duration:20,start:0,end:20,
            rate:1,status:"unresolved_pending_analysis",state:"unresolved",metadata:{},mapping:[[0,0],[20,20]]};
          window.draft={live:true,path:"",name:"Live synchronization",generation:10,
            duration:75,fps:25,tracks:[{id:"A",kind:"video",name:"CAM",clips:[0]}],clips:[clip],graph:{}};
        }""")
        page.wait_for_function("opensyncTest.state.generation===10")
        page.evaluate("""() => {
          const t=opensyncTest;
          t.zoom(32);t.pan(4);t.seek(13);t.inspect(t.state.project.clips[0]);
          window.scaleBefore=t.state.pps;
          Object.assign(draft.clips[0],{start:10,end:30,mapping:[[0,10],[20,30]],
              status:"provisional_live_acoustically_supported_not_certified",state:"provisional"});
          draft.generation++;
        }""")
        page.wait_for_function("opensyncTest.state.generation===11")
        assert page.evaluate("""() => {
          const s=opensyncTest.state;
          return s.selected===0 && s.playhead===13 && s.pps===scaleBefore && Math.abs(s.left-4)*s.pps < 1 && s.project.clips[0].start===10
        }""")
        assert "1/1 linked" in page.inner_text("#liveBadge")
        snap("live")
        page.evaluate("""() => {
          started=false;draft.live=false;draft.path="completed.opensync";draft.generation++;
        }""")
        page.wait_for_selector("[data-step=review][aria-current]")
        assert page.is_hidden("#liveBadge")
        review_checks(page, snap)
        assert not errors,errors
        print("PASS",out)
    except Exception:
        snap("error")
        print(errors, page.locator("#status").inner_text(),page.evaluate("[...document.querySelectorAll(':invalid')].map(e=>[e.name,e.value,e.validationMessage])"))
        raise
    finally:
        browser.close()
