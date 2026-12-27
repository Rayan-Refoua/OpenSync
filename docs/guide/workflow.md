---
title: OpenSync V2 — Multicam synchronization for editors
description: Build and verify a multicamera timeline in OpenSync. Choose source groups, audition competing takes, correct recorder drift and export Premiere XML or OTIO.
outline: [2, 3]
---

<script setup>
import GuideShot from '../.vitepress/theme/GuideShot.vue'
</script>

# OpenSync V2 for editors

Three cameras cover a concert. Camera B stops for two seconds between files, but the field recorder runs through the gap. Use its clock to line up the cameras, check whether a clip landed on the right chorus, then deliver a sequence your assistant editor can verify.

This guide follows that job through the five sections of the Windows workstation in **0.2.1 Preview 2**. The stable 0.2.0 build has an earlier interface. [Download the workstation](https://github.com/Rayan-Refoua/OpenSync/releases/tag/v0.2.1-preview.2).

<GuideShot name="navigation" alt="The five workstation tabs from Sources to Export" caption="Work left to right. You can reopen an earlier stage when a decision changes." />

| Stage | What you decide |
| --- | --- |
| [01 · Sources](#sources) | Which originals and reference recordings belong in this session? |
| [02 · Synchronize](#synchronize) | Can these clips overlap? How much evidence should a placement need? |
| [03 · Review](#review) | Which matches hold up against picture and sound? |
| [04 · Revisions](#revisions) | Which version should become the working timeline? |
| [05 · Export](#export) | Which placements, tracks and audio files should reach the editor? |

**The working file is `OpenSync.opensync`.** Keep it with its revision folder. Together they preserve precise timing, evidence and review history. The XML generated during sync is an initial handoff. Export again from the revision you approve.

Select any screenshot to open it at full resolution. The completed timeline comes from a five-file sync of generated concert media. The source review, progress, competing matches and history panels illustrate a harder shoot.

## 01 · Sources {#sources}

### Build a recording set

Open **Sources → Add folders** to select camera and sound folders together. Use **Ctrl** or **Shift** to select several folders. OpenSync scans subfolders when synchronization starts. Use **Add files** for a playback master or a specific set of takes.

<GuideShot name="sources" alt="Three camera folders and a field recording selected, with the Next sync summary on the right" caption="Four paths can yield five recordings. Camera B contains B001.mp4 and B002.mp4. The right panel shows the plan for the next run." />

- **Keep the scratch tracks.** A camera microphone can carry the only sound shared with the recorder. Decide which channels to use in the mix after alignment.
- **Include a continuous source.** Camera A may stop before Camera B starts. A recorder that heard both can connect their positions through two separate matches.
- **Keep the camera roll structure.** Original names, folder boundaries and recording metadata help distinguish consecutive files from independent cameras. Check the tree for proxy duplicates, old exports and corrected WAVs before adding it.
- **For playback shoots, use the actual on-set master.** A count-in, alternate mix or shortened intro changes the relationship between the performance and the audio file.

**Filter by name or path** narrows the list for inspection. Removing a path affects the next run. **Clear** empties the selection. To resume, use **Open project** or drop the `.opensync` file or its project folder into the window. Opening a project also restores its source selection.

If **Media setup** reports missing tools, install FFmpeg and FFprobe there or add an existing installation to your system PATH and choose **Check again**. The portable Windows package includes both tools. [FFprobe stream and container metadata](https://ffmpeg.org/ffprobe.html).

### Check the sync plan

Check **Next sync** for the recording mode, matching profile, recovery depth, source review, reference and drift policy. **Configure synchronization** opens Guided setup. **Fine-tune engine settings** opens the detailed controls. For a project you already opened, use the **Synchronize** tab.

## 02 · Synchronize {#synchronize}

### Choose a preset

<GuideShot name="guided" alt="Guided synchronization with Continuous event, Balanced, Standard recovery, calibrated dates and a field recorder reference" caption="The concert plan uses the recorder as its timing reference. The left column controls matching. The right column controls reference, uncertainty and delivery." />

In **Guided setup**, start with a preset, then adjust the answers on the same screen. The preset changes the matching choices. Check the reference and delivery settings separately.

| Starting point | Structure and screening | Recovery and source review |
| --- | --- | --- |
| **Continuous event** | Continuous, Balanced, date estimates allowed | Standard, pause on ambiguity |
| **Repeated takes** | Separate takes, Strict, audio only | Standard, automatic grouping |
| **Mixed cameras** | Continuous, Balanced, audio only | Deep, always pause |
| **Fast assembly** | Separate takes, Balanced, audio only | Quick, automatic grouping |
| **Distant microphones** | Separate takes, Loose, audio only | Deep, pause on ambiguity |

**Continuous event** suits a concert, ceremony or panel where the recording order has meaning. **Separate takes** suits a music video or repeated scene. Several takes can legitimately occupy the same interval against a master.

For a concert with weak scratch audio, start with **Distant microphones**, then switch the structure to **Continuous event**. Decide whether to allow estimates. For a music video, start with **Repeated takes** and keep takes independent even when their filenames are consecutive.

**Current settings** restores the saved matching choices. **Keep my values** preserves custom verification thresholds when changing other answers. Selecting Strict, Balanced or Loose replaces those values.

### Reference and gaps

**Timing reference → Choose recording** gives the selected input preference as the clock for its connected group. Choose the board recording when the edit must follow that master. Choose a continuous camera when its picture timing matters most. **Auto** lets the engine choose. Two independent sessions need a shared event or recording to establish a common position.

In continuous mode, **Allow estimates** permits OpenSync to use calibrated dates and recording order when sound is missing. **Audio only** requires acoustic placement. If the camera clock consistently ran an hour fast, the intervals between files can still be useful. If all the files acquired the same timestamp during a copy, use Audio only.

**Recorder order → Use supported order to guide search** lets the engine investigate a likely location first. **Allow independent placement** disables chronological shortcuts and file-time estimates. Check this choice if a shoot has restarts, resets or overlapping takes.

**Uncertain acoustic matches** controls how you see the result.

- **Queue for review** keeps candidates in Match Review without putting their tentative positions on the timeline.
- **Show flagged proposals on the timeline** lets you inspect provisional positions in context.
- **Keep out of main export · separate sequence** routes unmatched material to a separate sequence. Check **XML settings** before delivery. Choosing a new handling option in Guided setup also clears the option to include provisional placements.

**Audio drift on export** controls whether eligible recorder files can receive corrected copies. Set the lead and lag limits for the delivery. [See the drift example](#drift).

Choose **Apply settings** to return to the workstation. **Apply & synchronize** starts the run. Select a parent directory outside the camera rolls. OpenSync creates a dated project directory inside it.

### Review source groups

<GuideShot name="groups" alt="Source review showing three camera groups and one audio recorder with Camera B marked as a single stream" caption="B001 and B002 were consecutive segments from one camera. Only that group is marked as a single recording stream." />

Select **Always pause** or **Pause to inspect groups** when you need to intervene. **If ambiguous** pauses when the detector encounters conflicting clues. **Automatic** proceeds with its proposed groups.

The review opens after metadata inspection. An original device identifier can link files across directories. Otherwise the detector uses clues such as folder, filename family, frame dimensions, container and audio layout. A shared transcoder can make unrelated cameras look alike.

1. Check every group against the camera report. If all cameras landed in one source, look for duplicate counters or identical transcode settings.
2. Select clips of one media type. Choose a destination and **Move to source**, or use **Split to new source**. Audio-only files and video files have separate groups.
3. Enable **Single recording stream · clips cannot overlap** only for a recorder that physically could not record both clips at once. Leave it off for simultaneous feeds, duplicated coverage and independent takes.
4. Choose **Continue sync**. Reviewed assignments can carry over when you re-sync the same originals.

A source group describes the recorder. A timeline lane describes where clips fit. Overlapping recordings can require additional lanes. A single-source warning is a reason to check grouping before relying on chronology.

<GuideShot name="chronology" alt="Recorder grouping controls for live timeline, source review, file-time estimates and chronological shortcuts" caption="Engine settings → Recorder grouping. You can turn off the shortcut search while retaining file-time estimates for manual inspection." />

For an eligible single stream, the engine can skip already occupied intervals during later recovery when independently validated coverage supports those exclusions. It keeps a guard around edit boundaries. Disable **Use chronological search shortcuts** to investigate an incorrect ordering assumption. [Source detection and search exclusions](./timing.md).

### Follow the run

<GuideShot name="draft" alt="Timing-model progress showing six of nine pairs checked and the next graph stage" caption="The progress bar tracks stages. Pair counts describe the current stage, so six of nine pairs does not predict the remaining wall time." />

**Live timeline** shows provisional placements while the engine works. A linked count can include separate groups. A clip may move when later evidence changes its best position. Turn the preview off before a large run to reduce intermediate layout work. If the run appears stalled, check the last completed pair and the stage timer before cancelling.

<GuideShot name="activity" alt="Engine activity with stage and pair messages and a filter for evidence or errors" caption="Use Engine / Media Activity to follow a long job. Filter to Evidence for pair results or Warnings + errors for media problems." />

| What you see | What the engine is doing |
| --- | --- |
| Reading metadata and extracting fingerprints | Inspecting streams and identifying distinctive changes in the sound. |
| Discovering and verifying candidates | Finding plausible time differences, then testing the matching region against other offsets. |
| Searching unresolved recordings | Looking for weak connections that the initial search missed. |
| Evaluating timing models | Checking whether the same offset holds across the overlap or changes with time. |
| Solving independent timing anchors | Checking whether different routes through the recordings agree on the same placement. |
| Distributed search and refinement | Combining evidence from separated parts of a clip, then checking timing again. |
| Building project and Premiere XML | Saving the project and translating the selected placements to an editor sequence. |

A long timing pass can involve many checks on a single pair. Watch the pair counter, last recording names and activity log. During source reads, the file progress and estimated time apply to the current work. [Engine stages and timing profiles](./engine.md).

### Search depth

If a camera recorded the event but the engine missed it, first ask whether the search reached that part of the reference. If it did, check the reason in Match Review. **Recovery** controls how broadly OpenSync looks. **Verification** controls how convincing a proposed match must be.

<GuideShot name="recovery" alt="Engine settings showing acoustic recovery and the two reference-duration budgets" caption="Search depth controls how much material is examined. The budgets count hours of source audio, independent of elapsed processing time." />

- **Off** skips distributed recovery. **Quick** narrows follow-up searches. **Standard** in Guided setup corresponds to **Balanced** in Engine settings.
- **Deep** is a useful second pass for quiet, distant or short recordings. **Forensic** checks all eligible distributed pairs and disables early exits. Use it when the extra coverage is worth the time.
- Leave the **Long-reference search budget** and **Distributed recovery cap** at zero to use the preset. Increase the relevant limit if a long master has many possible regions and the useful material falls late in the recording.

### Verification thresholds

Imagine sliding camera B's scratch track along the recorder until two snare hits line up. OpenSync first looks for distinctive audio landmarks. It then asks whether the alignment holds across other parts of the take and how well competing positions score.

**Waveform correlation** measures similarity as one recording slides past another. The peak suggests a time difference. A repeated beat can produce several peaks. **Spectral flux** measures how the energy in different frequency bands changes from moment to moment. The attack of a note can survive a change of microphone even when the waveforms look different. [Cross-correlation and delay](https://en.wikipedia.org/wiki/Cross-correlation) · [Reading a spectrogram](https://manual.audacityteam.org/man/spectrogram_view.html).

<GuideShot name="verification" alt="The six verification controls, with the Balanced values visible" caption="Synchronize → Engine settings → Verification. Orange highlights identify changed values. Use the curved arrow to reset an individual setting." />

| Control | Balanced | How to interpret a change |
| --- | ---: | --- |
| Minimum waveform correlation | 0.100 | Raise it if weak, unrelated waveforms pass. A lower value can retain genuine matches from very different microphones. |
| Minimum spectral flux correlation | 0.250 | Raise it when unrelated transients keep matching. Lower it cautiously when room noise obscures shared attacks. |
| Minimum ratio over wrong-offset controls | 1.500 | A proposed position must outperform deliberately wrong positions by this factor on applicable checks. Raise it when repeated beats score nearly as well. |
| Minimum correlation lead over controls | 0.035 | Requires an absolute score advantage as well as a ratio. This helps when both scores are tiny. |
| Runner-up confidence ratio for ambiguity | 0.800 | A runner-up at 85% of the leader can trigger review. Raising the threshold to 0.90 flags fewer close contests. |
| Event grouping tolerance | 150 ms | Groups nearby timing hypotheses. Reduce it to keep rapid events distinct. Increasing it can group echoes of one event and can also merge separate hits. |

These scores are similarity tests. A score of 0.25 measures agreement on that test. It has no direct conversion to a probability of a correct edit. **Strict** raises the first four values to 0.14, 0.32, 1.65 and 0.045. **Loose** lowers the first two to 0.085 and 0.22. Both keep the ambiguity ratio and grouping tolerance.

When changing a threshold, test one known match and one convincing wrong take. Check both ends of the overlap. If the wrong take starts passing, revert the change. Custom verification values also bypass the chronological shortcuts.

### Timing profiles

<GuideShot name="timing" alt="Automatic timing profiles, guarded global timing and the full late refinement setting" caption="Timing models controls the number and timing of checks. The audio sample rate stays the same." />

- **Automatic** uses dense coverage for ordinary workloads. It can reduce the window count on long, well-supported overlaps when enough work can be saved.
- **Dense** measures the complete schedule. Choose it for possible dropouts, abrupt changes or a critical long-form dialogue edit.
- **Adaptive** is experimental. It samples 25 windows on qualifying long overlaps and falls back to dense coverage if the results disagree. A brief change between samples can escape detection.
- **Guarded global timing** is experimental and off by default. It tests a joint clock and offset fit across a group with redundant links. Compare it on a separate run when several cameras cover the same event.
- **Late recovery refinement → Full pass during sync** finishes the timing checks during the run. **Defer to selected clip review** saves leads for targeted retry. Expect more clips to require review.

### CPU, RAM and disk

<GuideShot name="resources" alt="Analysis input, fingerprint readers, managed RAM and automatic CPU workers" caption="Engine settings → CPU, RAM & disk. The reader limit and CPU worker count control different parts of the job." />

With **Engine CPU workers** at 0, OpenSync uses available logical cores. Set a smaller number if the NLE is rendering at the same time. The **Managed RAM budget** limits analysis and visualization buffers. Browser, GPU and decoder allocations add to that budget.

For uncached fingerprinting, **Measure and adapt** compares decoded audio throughput with one and two readers when the job is long enough. A sustained loss greater than 5% during the 20-second comparison returns new work to one reader. A short job can finish before the comparison.

One mechanical disk has one head. Reading multiple files can spend much of the time seeking. OpenSync schedules a single active source read per detected HDD, while separate physical disks can work independently. **One reader** is useful on a busy shared drive. **Up to two readers** permits concurrent work within the physical storage limits.

**Analysis input → Automatic** can read audio directly from supported MP4 and MOV files on confirmed SSDs. **Buffered** uses the standard FFmpeg path. [Storage behavior and throughput measurement](./performance.md).

## 03 · Review {#review}

### Read the timeline

<GuideShot name="timeline" alt="The completed concert timeline with three active cameras, the field recording and B001 selected at 14 seconds" caption="At 00:00:14.000 the three cameras and recorder overlap. B001 starts at 4 seconds, ends at 26 and leaves a two-second gap before B002." />

Start with **Fit**. Look for unexplained gaps, overlaps within a camera roll and a recorder that ends unexpectedly early. Then select a clip and press **F** to focus it. **Find clip** or **Ctrl+F** locates a filename across the project.

<GuideShot name="lanes" alt="Four lanes with separate audition switches, track order buttons and a playhead crossing the clips" caption="Camera B occupies a single lane across its two files. The recorder spans the gap. Track arrows change the viewing order." />

Use **ON** to audition up to two lanes. Start with the recorder alone, then bring in one scratch track. A double attack or hollow sound can indicate a delay. Check picture before correcting it. Turning a lane off affects audition only. Use the up and down arrows to arrange the view, then check export grouping separately.

<GuideShot name="transport" alt="Timeline selection, hand, transport, time display, zoom and frame controls" caption="The transport shows timeline time in milliseconds. Use the ruler or playhead to scrub." />

| Task | Default controls |
| --- | --- |
| Navigate | **Ctrl+wheel** zooms at the pointer. **Shift+wheel** pans. **H** selects the hand tool and **V** restores selection. |
| Play | **Space** plays or pauses. **J / K / L** shuttle backward, stop and shuttle forward. |
| Inspect a cut | **Up / Down** jump between edit points. **Left / Right** step one frame. Hold **Shift** for five frames. |
| Reframe | **Home / End** go to the sequence bounds. **Backslash** fits the timeline. **Frames** toggles thumbnails and **Follow** tracks the playhead. |

The frame-step grid starts with the dominant rate by occupied duration on the longest video lane. Changing the grid affects navigation. The project keeps its precise timing. Check the exported sequence rate separately.

<GuideShot name="find" alt="Filename search for B00, listing the matching B camera recordings" caption="Use a shared prefix to locate a camera roll. Select a result and choose Jump to clip to inspect it at its start." />

### Monitor and audition

<GuideShot name="monitor" alt="Workstation playback settings for video feeds, audio fallback and monitor layout" caption="Workstation → Playback & monitor. Start with four feeds and let the grid expand with active cameras." />

**Pin** a camera to prefer it when its footage covers the playhead. The monitor can replace a finished angle with an active one. Choose the grid position, rows and columns for your screen. The limit is configurable up to 16 feeds. Start with fewer for long-GOP footage or a slow drive.

**Auto-switch audio in gaps** temporarily auditions other tracks when neither selected lane has audio. Your selection resumes when either becomes available. Turn it off when checking for a missing recording or an intentional break.

Playback buffers ahead. If a seek stalls, watch the buffer indicator, reduce the feed count or **Collapse** the monitor for audio-only review. For customization, use **Workstation → Keyboard**. [Desktop playback and diagnostics](../DESKTOP.md).

<GuideShot name="background" alt="Workstation controls for background activity, decoder workers and thumbnail workers" caption="Workstation → Background jobs. Set Foreground only when a shared drive is busy. Reduce thumbnail workers before increasing decoder concurrency." />

The status bar reports CPU and memory use. Hover for the process breakdown and system CPU load. If preview generation competes with the NLE, lower **Background intensity**. Keep the disk reader limit under **Engine settings** for the actual sync job.

### Recording Inspector

<GuideShot name="inspector" alt="B001 inspector with source duration, model rate, clock difference, residual, component and timing knots" caption="B001 spans 22 seconds from 4 to 26. The rate is 1.0, so its placement needs a constant offset. The fit residual is 1 ms." />

| Field | Editorial meaning |
| --- | --- |
| Timeline in / out | The placed span in sequence time. Compare its length to source duration. |
| Model rate and clock difference | How source time maps to timeline time. At 1.0 the two advance together. A 40 ppm difference accumulates to about 144 ms in an hour. |
| Fit residual | The remaining mismatch between timing observations and the model. A small residual can coexist with a consistent acoustic delay. |
| Component | A set of recordings linked by timing evidence. Two separate components can each be internally aligned and have unknown timing relative to each other. |
| Timing knots | Points mapping source time to timeline time. Open **Exact timing mapping** to see where the slope changes. Check playback on both sides of any change. |
| Pair evidence and source metadata | Inspect which other clips support the placement, their timing and the original frame and audio formats. |

**Supported** means the available acoustic evidence favors the placement. **Validated** means the applicable independent checks passed. **Provisional** marks a hypothesis. A magenta **Chronological estimate** comes from recording order or dates. **Unresolved** means the position relative to the main group is unknown. A manually accepted placement records the editor's judgment. [Status definitions](./terms.md).

### Acoustic delay vs. drift

A mic 34 metres farther from the same sound source can hear the event about 100 ms later. At 25 fps that is roughly 2½ frames. If the delay is steady, compare a visible impact with the master recording before moving the picture. A camera moving through the venue can also change the arrival time.

Check a clap, drum strike or consonant near the beginning, middle and end. A discrepancy that grows steadily suggests a clock-rate difference. An abrupt jump calls for a check around a recording break or dropped material. An echo can make the strongest sound arrive after the direct sound. [Speed of sound](https://en.wikipedia.org/wiki/Speed_of_sound) · [Clock drift](https://en.wikipedia.org/wiki/Clock_drift).

### Retry missing matches

<GuideShot name="attention" alt="Recordings to review with a competing candidate on B001 and a retry option for B002" caption="In this review example, B001 has two possible positions. B002 has no supported timing match. The two clips need different actions." />

**Needs attention** collects uncertain placements, missing media and candidates that need an editorial decision. Start with **Locate media** for offline sources. OpenSync searches by filename and byte size for the current session. Check the original path and the picture before trusting a relink.

- **A/B review** opens a saved candidate. Use it when the question is which position fits.
- **Select for retry** starts a targeted investigation. Use it when you need more evidence.
- **Show on timeline** takes you to the clip. A silent recording cannot provide new waveform evidence.

For several problem clips, **Ctrl-click** them on the timeline and choose **Retry selected clips**. Use **All placed audio references** or select the recorder that actually covered the event. **Broader search** adds distributed search for eligible clips shorter than five minutes. With deferred refinement, it starts unchecked so you can test saved leads first. **Search selected clips** saves new proposals and opens the first one for review.

### Match Review

<GuideShot name="review" alt="Match Review with candidate cards, reference and candidate video, waveforms, transport and evidence" caption="Review → Review matches. The queue is on the left, the audition is in the centre and the evidence is on the right. The footer describes what the next decision will do." />

Search either filename, reason or offset. **Pending** shows decisions still to make. **Decided** includes draft decisions. **Audit** lets you inspect chronology-guided acoustic matches. One recording can account for several candidates.

<GuideShot name="evidence" alt="A plus-four-second offset with four supporting windows, a 6 ms worst residual and another candidate at 16 seconds" caption="Both locations have acoustic support. The independent audit passed at +4 seconds, yet the evidence did not distinguish the two events." />

Read **A − B** as the difference between source clocks. In this example, **+4.000 s** means B at 00:00:00 corresponds to A at 00:00:04. When B reaches 00:00:06, listen for the same event at A 00:00:10. **B on timeline** includes the reference's position and timing model.

**Why this pair?** shows the failed check when the project retained it. For example, a short clip may have too few independent windows. A lower correlation threshold cannot create a longer overlap. If the reason is competing locations, look for a distinctive event outside the repeated phrase.

<GuideShot name="audition" alt="Side-by-side video and aligned reference and candidate waveforms with the window selector and playback controls" caption="The slider selects a window within the overlap. Click a waveform to seek inside that window. The two video clocks show source time." />

1. Set **Window** to 4 seconds for a first listen. Use 1 or 2 seconds for a sharp transient and 8 or 12 seconds for a spoken passage.
2. Press **Space** and **S** to alternate between A and B while both follow the same audition clock. **W** mixes both. **R** loops the window.
3. Press **E** to sample another section. Check the beginning and end if you suspect drift. **Match levels** attenuates the louder side by up to 18 dB for listening. **Fit waves** scales the drawings independently.
4. Choose **Other positions for this clip**. OpenSync retains the same moment in B where it fits both overlaps. Compare the spoken lead-in, an audience reaction, a camera flash or the drummer's next gesture.
5. If the two choices remain indistinguishable, use **Q** to skip. Use **A / D** to move between rows or **/** to search.

### Place, confirm or reject

| Footer action | Effect |
| --- | --- |
| **Place & next** · F | Stage the candidate at the chosen offset relative to its reference. |
| **Place in group & next** · F | Align within a local group. The group's position relative to the main event remains unknown. |
| **Confirm & next** · F | Record human agreement while keeping the existing position. Check whether the clip still needs placement. |
| **Reject & next** · X | Reject this offset. The other locations remain available. |
| **Audit only** | Inspect the audio and video of an existing match without changing its placement. |

**Ctrl+Z** reverses the last draft decision or batch. The header counts unsaved edits. **Save & return** writes the complete review session as one revision. If saving fails, the draft stays open for retry.

### Batch decisions

<GuideShot name="batch" alt="Batch tools with waveform verification and the minimum audit windows and maximum residual controls" caption="The panel starts with two audit windows and a 25 ms residual limit. Both operations cover the whole pending queue, including hidden rows." />

**Verify waveforms** checks eligible pending pairs against source audio and independent windows. Qualifying placements enter the draft. Inspect the result before saving.

**Batch confirm** works from saved audits. It requires a single eligible offset, a placed reference and a passing independent audit. Competing choices stay in the queue. For a dialogue shoot, try a minimum of four windows and a maximum residual of 10 ms, then compare the eligible list with the default list.

1. Choose **Preview batch** and read the counts for placements and confirmations.
2. Leave **Apply eligible timeline placements** off to record agreement only. Enabling it allows placement when a saved constant fit qualifies.
3. Choose **Stage batch**. Inspect the draft, undo the entire batch if needed, then **Save & return**.

### Reject a relationship

In the inspector, expand **Review individual relationships**. If B001 matches the recorder correctly but has a false link to Camera C, **Reject** that pair. OpenSync re-solves the remaining relationships. **Restore** brings the pair back.

Use **Reject this placement** for a recording whose position you want to keep unresolved. **Restore placement evidence** reverses that decision. These inspector actions save revisions directly. In Match Review, rejecting a candidate applies to an individual offset.

## 04 · Revisions {#revisions}

### Compare solutions

<GuideShot name="revisions" alt="Revisions toolbar with Solution history, Undo review change, Re-evaluate evidence and Add date estimates" caption="Use Revisions for a saved solution. Use Synchronize when the job requires a new search." />

<GuideShot name="history" alt="Solution history with the initial sync, a review session and a later rejected relationship" caption="Select a revision and choose Open selected revision. That version becomes active for inspection and export." />

| Goal | Command |
| --- | --- |
| Return to the parent of the active revision | **Undo review change**. Both versions remain in history. |
| Compare an older solution | **Solution history → Open selected revision**. Check the same clip and playhead position across the two versions. |
| Rebuild from existing measurements | **Re-evaluate evidence**. Uses the current mode and file-time setting, preserving explicit rejections. |
| Fill eligible gaps in a continuous event | **Add date estimates**. Enable Chronological event and Allow file-time estimates first. |
| Run a fresh audio search | **Synchronize → Re-sync current sources**. Uses the project's originals and current settings, carrying forward explicit manual rejections. |
| Change only the delivery | Open **Export** and adjust the export settings. |

**Add date estimates** uses the saved recording order, durations and clock relationships. For example, if A and C are anchored and B fits the gap, the dates can propose a position for B. A pause or inconsistent clocks can make that inference unreliable. **Audio refined** indicates that acoustic checks refined an estimate. It retains its chronological status.

### Project files

Keep the base `OpenSync.opensync`, its `.active-review` pointer when present, and the complete `Solutions` folder together. Revisions share the base project's evidence. Preserve the source directory structure and any corrected WAVs referenced in the export.

Keep **Waveform Peaks** for faster reopening. The desktop can reuse matching peaks from recent projects. These are display data. A fresh sync still needs audio evidence. [Project files and interchange](./projects.md).

## 05 · Export {#export}

### Track layout and FPS

<GuideShot name="export" alt="Export bar with XML settings, XML and OTIO buttons and a separate sequence policy excluding provisional placements" caption="The policy summary shows what will happen to unmatched and provisional material. Check it after opening a different revision." />

Use **XML settings** before either export. The dialog is titled **Premiere XML options**, but both writers use the placement, unmatched-media and drift choices. The project summary marker is a Premiere feature. Choose **Apply**, then **Export XML** or **Export OTIO**. Select a parent folder for a new dated export. **Open output folder** opens the original project directory, so use the path in the export log to locate the new delivery.

<GuideShot name="layout" alt="Timeline layout with family grouping, the 150 ms export residual limit, summary marker and reversed track order" caption="Timeline layout controls how the solved recordings appear in the editor. The summary marker and reversed track order are enabled here." />

- **Folder and filename family** separates different naming patterns in a shared folder. **Folder only** is useful when each recorder already has its own directory. Overlaps may require additional tracks in either layout.
- **Reverse Premiere track order** places the top OpenSync track at the bottom of the exported stack. Check the resulting V1 and A1 assignments before building a multicamera sequence.
- **Project summary marker at time zero** adds the project name, engine version, sequence rate, recording and placement counts, and unmatched policy to the XML.
- **Export residual limit** is a presentation budget. The default is 150 ms. The exporter accounts for model error and frame rounding. A tighter limit can move a clip into the unresolved set. For dialogue, try 40 ms on a comparison export and check the manifest for changes.

**Mixed frame rates** deserve a separate check. The export chooses the most frequent source video rate by recording count, with a higher rate winning a tie. The workstation's stepping grid can therefore differ from the exported sequence. For example, a single long 25 fps camera and six short 50 fps clips can produce a 25 fps review grid and a 50 fps export.

### Unmatched clips

<GuideShot name="unmatched" alt="Uncertain clips settings with provisional placements excluded and Separate sequence selected" caption="For a clean main sequence, leave provisional placements off and select Separate sequence. Keep the unresolved material available for a second pass." />

**Include provisional placements in XML** allows eligible proposals into a comparison export. Look for review labels and inspect them before cutting. An estimate can be useful for locating a shot even when the sound is missing.

| Policy | When to use it |
| --- | --- |
| **Append** | Deliver one sequence with unresolved clips after the synchronized material. |
| **Keep local sync groups on dedicated tracks** | Preserve internally aligned groups whose position against the main event is unknown. |
| **Separate sequence** | Keep the main edit clean and give the assistant editor a separate place to investigate unresolved footage. |
| **Append in recording order** | Preserve known succession in the unmatched section. The spacing there is editorial layout. |
| **Append disabled** | Keep unresolved clips visible in Premiere without enabling them for playback. |
| **Omit from timeline** | Deliver only the selected material. The project still contains the originals and evidence. |

### Correct recorder drift {#drift}

<GuideShot name="drift" alt="Audio drift correction enabled with 50 ms allowed lead and 70 ms allowed lag" caption="The two tolerances are directional. A recorder that becomes 60 ms early crosses the default lead limit. A recorder that becomes 60 ms late stays within the default lag limit." />

A recorder that starts in sync and falls 144 ms behind over an hour has a different problem from a track that is consistently late by 144 ms. Use **Correct drift with new WAVs** for the first case when the timing model supports it. For the second, check the offset and acoustic arrival time.

OpenSync can generate a 24-bit WAV for eligible audio-only recordings. It writes the file beside the original with a unique name ending in `_driftCorrection.wav`. The export references that copy. The source folder must be writable and support hard links. Include the corrected file in your media handoff.

**Allowed audio lead** defaults to 50 ms. **Allowed audio lag** defaults to 70 ms. Tighten them for a close dialogue edit when you can hear or see the difference. If you choose **Use original recordings** in Guided setup, check for clips that exceed the presentation budget.

Video retains its native speed. The exporter can divide a drifting video into segments to approximate the timing. Check each segment boundary for gaps and repeated frames. [Interactive clock drift example](../index.md#clock-drift) · [Timing and chronology](./timing.md).

### Import into Premiere Pro

1. Use **File → Import** and select `OpenSync.xml`. Open the imported sequence. OpenSync writes FCP7 XML.
2. Check the project summary marker, sequence FPS, track order and clip count. Compare the sequence to `timeline-manifest.json`. Check the unresolved section or separate sequence and the list of omitted recordings.
3. Check source in/out and playback speed on a long camera file. Inspect each split around the cut. For a corrected recorder, confirm that the linked file is the new WAV and check the final beat against picture.
4. Check channel assignments and linked editing. Play an early and late overlap with the mix track soloed. Then audition scratch audio against the mix.
5. Once the sequence checks out, build your multicamera edit using the verified angles. Keep a copy of the imported sequence for reference.

[Adobe's XML import instructions](https://helpx.adobe.com/premiere/desktop/organize-media/import-files/migrate-from-final-cut-pro-x.html) · [Adobe's multicamera sequence workflow](https://helpx.adobe.com/premiere/desktop/edit-projects/set-up-multi-camera-sequences-for-editing/create-a-multi-camera-source-sequence.html).

### Deliver OpenTimelineIO

**Export OTIO** writes `OpenSync.otio`. When there are unresolved recordings and **Separate sequence** is selected, it also writes `OpenSync-Unresolved.otio`. The files carry timing, track structure, source ranges and external media references. Keep the media accessible to the receiving application.

Check the importer’s handling of multichannel audio, linked picture and sound, disabled clips and metadata. OpenSync represents multichannel audio as a source clip on an audio track. [OpenTimelineIO documentation](https://opentimelineio.readthedocs.io/en/latest/).

### CLI export

Use the path of the actual revision you approved. The desktop tracks the active version in the project folder. A command pointing to the base project exports that base solution.

```powershell
.\opensync-cli.exe sync --folders "D:\Concert\Camera A" "E:\Concert\Camera B" "D:\Concert\Camera C" --files "F:\Concert\Sound\Field recorder.wav" --reference "F:\Concert\Sound\Field recorder.wav" --mode chronological --output "D:\Sync\Concert"
```

```powershell
$revision = "D:\Sync\Concert\Solutions\solution-0123456789abcdef.opensync" # Substitute the saved revision filename.
.\opensync-cli.exe export $revision --output "D:\Delivery\Premiere" --unsynced separate-sequence --audio-early-ms 50 --audio-late-ms 70
.\opensync-cli.exe export $revision --format otio --output "D:\Delivery\OTIO" --unsynced separate-sequence
```

Use `sync --help` and `export --help` to check the available switches in your build. [CLI and native project reference](../NATIVE-GO-MIGRATION.md).

## Troubleshooting by symptom

| What you see | First check |
| --- | --- |
| The clip is at the end of the sequence | Inspect its component and status. A local group can have good internal alignment but no known connection to the main event. |
| The same chorus appears twice in Match Review | Compare an event outside the repeated section using the same moment in B. Keep both candidates open if the evidence is inconclusive. |
| A camera is missing from the monitor | Check whether it covers the playhead, whether it is offline and whether the active feed limit has been reached. |
| The picture is aligned at the head and wrong at the tail | Inspect clock difference and timing knots. Compare the last transient and check the corrected WAV link. |
| A magenta clip seems close but misses lip sync | Check the estimated uncertainty. Retry against a known recorder. For a delivery that requires acoustic placement, exclude the estimate. |
| A review decision is missing from the editor | Confirm the active revision, save the draft and export again. Import the file from the new dated folder. |
| A source changed after sync | Check file identity and modification time. Restore the original or re-sync the changed media before export. |

For handoff, send the reviewed interchange file, the referenced media including corrected WAVs, and the OpenSync project with its revisions. Keep the unresolved list with the edit notes. [Testing and known limits](./testing.md).
