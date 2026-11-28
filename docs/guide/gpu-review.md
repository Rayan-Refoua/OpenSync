# Optional GPU review

The Windows x64 accelerator compares saved provisional placements against competing source-audio offsets. Its scores help direct review. A score is a similarity measurement and has no effect on synchronization confidence, project history, or exported timing.

Open **Review → GPU review** and choose **Download accelerator**. OpenSync fetches the versioned GitHub Release asset, verifies its SHA-256, and installs it in your user cache. The download is about 318 MB. The regular installer ships without the model and runtime. The review tool requires a compatible DirectX 12 GPU and the same FFmpeg that OpenSync uses for synchronization.

Open a saved project and choose **Analyze saved placements**. The table compares the saved offset, the best one-second neural offset, and the best distant alternative from the same reference. Close scores are a reason to listen to both positions in Match Review.

```powershell
opensync-cli accelerator status
opensync-cli accelerator install
opensync-cli accelerator review "C:\Projects\Session\OpenSync.opensync"
```

Only the install command makes a network request. The review runs locally. It does not change the project or replace its DSP verifier. GPU-assisted synchronization is a separate research experiment.
