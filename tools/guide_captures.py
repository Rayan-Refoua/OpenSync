"""Capture the guide using the desktop frontend and a real five-file sync.

The preview harness supplies media and the completed project. It has no native
Windows dialogs, so source selection, an in-progress job and review examples
use illustrative bridge responses. No user media or personal paths are used.
"""
import subprocess


BRIDGE = r"""async () => {
    const project = await (await fetch('/test/project')).json();
    const clips = project.clips;
    if (clips.length !== 5) throw Error('Expected five demo recordings');
    const paths = ['D:/Concert/Camera A', 'E:/Concert/Camera B', 'D:/Concert/Camera C',
        'F:/Concert/Sound/Field recorder.wav'];
    const defaults = {
        mode:'clips', analysis:{}, resources:{workers:0,memoryMiB:4096,background:'balanced',
        decodeWorkers:2,thumbnailWorkers:1,maxVideoFeeds:4}, shortcuts:{},
        layout:{position:'right',rows:3,columns:1}, audioEarlyMS:50, audioLateMS:70
    };
    const cfg = {...defaults,mode:'chronological',sourceReview:'ambiguous',
        referenceSource:paths[3],unmatchedPolicy:'separate-sequence'};
    const status = {events:[],stage:'Ready',detail:'',inputs:paths.length,running:false,
        visualization:{cacheBytes:0,active:0}};
    window.demo = {project, status};
    window.go = {main:{App:{
        GetSettings:async()=>structuredClone(cfg), DefaultSettings:async()=>structuredClone(defaults),
        SelectedInputs:async()=>paths, Status:async()=>structuredClone(status),
        GetProject:async()=>project, ReviewSolution:async()=>project,
        SolutionHistory:async()=>[
            {path:'Concert/OpenSync.opensync',label:'Original synchronization'},
            {path:'Concert/Solutions/01.opensync',label:'Review · 2 match decisions'},
            {path:project.path,label:'Review · 1 rejected relationship'}]
    }}};
    return clips.map(c=>[c.name,c.state,c.start,c.rate]);
}"""

SOURCE_PLAN = """() => {
    const {status, project} = demo;
    status.running=true;
    status.stage='Review recording sources';
    status.sourceReview = {id:'demo',plan:{version:1,warnings:[],
        clips:project.clips.map(c=>{
            const label=c.video ? 'Camera '+c.name[0] : 'Field recorder';
            return {id:c.id,name:c.name,path:c.source,mediaType:c.video?'video':'audio',
                basis:c.video?'filename_profile':'profile',
                format:c.video?'640 × 360 · 25 fps':'16 kHz · 1 ch',
                assignment:{group:label,label,exclusive:label==='Camera B'}};
        })}};
}"""

DRAFT = """() => {
    const {project, status} = demo;
    delete status.sourceReview;
    status.stage='Evaluating timing models';
    Object.assign(status, {stageCompleted:6,stageTotal:9,stageSeconds:8});
    status.detail='Checking timing across the overlap';
    status.events=[
      {seq:1,kind:'stage',message:'Verifying candidate pairs',time:'14:02:11'},
      {seq:2,kind:'pair',message:'Camera A and field recorder · acoustic support',time:'14:02:13'},
      {seq:3,kind:'stage',message:'Evaluating timing models',time:'14:02:14'}
    ];
    const live=structuredClone(project);
    live.live=true;
    live.path='';
    live.clips.forEach(c=>{c.state='provisional';c.status='provisional_live_acoustically_supported_not_certified'});
    opensyncTest.setProject(live);
}"""

REVIEW = """() => {
    const {project} = demo;
    const index = name=>project.clips.findIndex(c=>c.name.startsWith(name));
    const a=index('A001'), b=index('B001'), c=index('C001'), d=index('B002');
    const query=project.clips[b];
    query.state='provisional';
    query.status='competing_event_reference_coverage';
    query.reviewCount=2;
    project.clips[d].state='unresolved';
    project.clips[d].status='unresolved';
    project.clips[c].reviewCount=1;
    project.manualCandidates=[
      {id:'one',reference:a,query:b,shift:4,canAccept:true,status:'competing_event_reference_coverage',
        timingAudit:{passes:true,supported_windows:4,maximum_residual_seconds:.006}},
      {id:'two',reference:a,query:b,shift:16,canAccept:true,status:'competing_event_reference_coverage',
        timingAudit:{passes:true,supported_windows:3,maximum_residual_seconds:.011}},
      {id:'three',reference:a,query:c,shift:9,canAccept:false,status:'corroboration_required',
        timingAudit:{passes:true,supported_windows:5,maximum_residual_seconds:.004}}
    ];
    opensyncTest.setProject(project);
    opensyncTest.inspect(query);
}"""


def capture_guide(page, output):
    page.set_default_timeout(5000)
    print(page.evaluate(BRIDGE))
    page.set_viewport_size({"width": 1600, "height": 1020})

    def shot(name, selector=None, crop_height=None, crop_width=None):
        page.wait_for_timeout(350)
        box = None
        if selector:
            box = page.locator(selector).bounding_box()
            if not box:
                raise RuntimeError(selector)
            if crop_width:
                box["width"] = min(box["width"], crop_width)
            if crop_height:
                box["height"] = min(box["height"], crop_height)
        raw = output / (name + ".png")
        page.screenshot(path=raw, clip=box)
        subprocess.run(["ffmpeg", "-v", "error", "-y", "-i", raw,
                        "-c:v", "libwebp", "-q:v", "94", raw.with_suffix(".webp")], check=True)
        raw.unlink()

    def tab(name):
        page.click(f'[data-step="{name}"]')

    def category(label, name):
        page.locator("#categories button").filter(has_text=label).click()
        # Trim the empty lower part of shorter settings categories.
        bottom = page.locator("#settingRows .settingWithHelp:visible").last.bounding_box()
        dialog = page.locator("#settingsDialog").bounding_box()
        height = bottom["y"] + bottom["height"] - dialog["y"] + 20
        shot(name, "#settingsDialog", crop_height=height)

    page.wait_for_selector("#inputList > div")
    shot("sources", "#sourceBoard", crop_height=540)
    shot("navigation", ".workflow", crop_width=680)
    tab("sync")
    page.click("#presetStrip button:has-text('Continuous event')")
    shot("guided", "#syncSetupDialog")
    page.click("#closeSyncSetup")
    page.click("#syncSettings")
    category("Recorder grouping", "chronology")
    category("Verification", "verification")
    category("Timing models", "timing")
    category("Search depth", "recovery")
    category("CPU, RAM", "resources")
    page.click("#closeSettings")
    page.evaluate(SOURCE_PLAN)
    page.wait_for_selector("#sourceReviewDialog[open]")
    shot("groups", "#sourceReviewDialog")
    page.evaluate(DRAFT)
    page.wait_for_selector("#liveBadge")
    shot("draft", "#currentState", crop_width=760)
    shot("activity", "#activity")
    page.evaluate("""() => {
        demo.status.running=false;
        demo.status.stage='Sync complete';
        demo.status.events=[];
        demo.status.outcome='complete';
        opensyncTest.setProject(demo.project);
        opensyncTest.inspect(demo.project.clips.find(c=>c.name==='B001.mp4'));
        opensyncTest.seek(14,false);
    }""")
    page.wait_for_selector('[data-step="review"][aria-current]')
    page.wait_for_timeout(6200)
    page.locator("#inspector .path").evaluate("el=>el.textContent='E:/Concert/Camera B/B001.mp4'")
    shot("timeline")
    shot("inspector", "#inspectorPanel", crop_height=743)
    shot("lanes", "#timeline", crop_height=534)
    shot("transport", ".transport")
    page.click("#findClip")
    page.locator("#findClipDialog input").fill("B00")
    shot("find", "#findClipDialog")
    page.click("#cancelFindClip")
    page.click("#settingsButton")
    category("Playback", "monitor")
    category("Background jobs", "background")
    page.click("#closeSettings")
    page.evaluate(REVIEW)
    page.wait_for_selector("#openMatchReview:enabled")
    page.click("#nextAttention")
    shot("attention", "#attentionDialog")
    page.click("#attentionClose")
    page.click("#openMatchReview")
    page.wait_for_selector("#matchPlay:enabled")
    page.wait_for_timeout(3200)
    shot("review", "#matchReviewDialog")
    shot("evidence", "#mrEvidence", crop_height=585)
    shot("audition", ".matchComparison")
    page.click("button:has-text('Batch tools')")
    shot("batch", ".mrInspector", crop_height=610)
    page.click("#matchReviewDialog .mrTabs button:first-child")
    page.evaluate('document.querySelector("#matchReviewDialog").close()')
    tab("history")
    page.evaluate("demo.project.graph.solution_revision = {parent_project: 'Concert/OpenSync.opensync'}")
    shot("revisions", "[data-panel=history]")
    page.click("#solutionHistory")
    shot("history", "#historyDialog")
    page.click("#closeHistory")
    tab("export")
    shot("export", "[data-panel=export]")
    page.click("#exportSettings")
    category("Timeline layout", "layout")
    category("Uncertain clips", "unmatched")
    category("Audio drift", "drift")
    page.click("#closeSettings")
