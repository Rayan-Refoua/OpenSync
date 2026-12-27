# Desktop workstation

Start with the [illustrated V2 editor guide](./workflow.md) for a complete session.

The Windows workstation combines source selection, synchronization settings, a multitrack waveform timeline, multicamera monitoring, an inspector, diagnostics, and project history. Waveform peaks are visualization data and do not constitute synchronization evidence.

On Windows x64, the workstation checks for FFmpeg and FFprobe at startup. When either tool is missing, **Media tools setup** can download and install both for your account. The first setup uses aria2c and shows bytes, speed, ETA, and active connections. You can cancel, retry, or install the tools yourself and choose **Check again**. Managed tools live under `%LOCALAPPDATA%\OpenSync\media-tools` and are available to the desktop and CLI without changing PATH. Existing packaged tools and tools on PATH are detected on launch.

Match Review presents competing placements with waveforms and available video. Audition windows can be adjusted and shuffled. Use A/B audio to compare the recordings, then accept, confirm, or reject a candidate. Decisions remain in a draft until you choose **Save & return**. Use **Ctrl+Z** in Match Review to undo the last draft edit or batch. Once saved, the whole session appears as one entry in **Solution history**.

Open **Batch confirm** to filter corroboration candidates by their minimum number of independent audit windows and maximum audit residual. **Preview batch** shows the exact pairs before you stage them. Competing and ambiguous choices stay in the queue. The default records your confirmation. Enable **Apply eligible timeline placements** to also apply a saved constant timing fit when the clip can be placed. Batch decisions carry human-review provenance.

The monitor follows the timeline playhead and displays active camera feeds. Buffering, decoding limits, and source storage speed affect smooth playback. The desktop backend and frontend are in `internal/desktop/` and `desktop/`.

See the detailed [desktop notes](../DESKTOP.md) and [user workflow](./workflow.md).
