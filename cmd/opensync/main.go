package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"sort"

	"opensync/internal/audio"
	"opensync/internal/autosync"
	"opensync/internal/syncgraph"
)

type CacheEntry struct {
	Source          string  `json:"source"`
	Cache           string  `json:"cache"`
	DurationSeconds float64 `json:"duration_seconds"`
}

func main() {
	var err error
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	switch {
	case len(os.Args) == 2 && os.Args[1] == "--version":
		fmt.Println("OpenSync " + autosync.BuildVersion)
		return
	case len(os.Args) == 1 || (len(os.Args) == 2 && (os.Args[1] == "--help" || os.Args[1] == "-h")):
		fmt.Println("OpenSync — automatic synchronization and editable Premiere timelines\n\n" +
			"Synchronize files and save both the precise project and Premiere XML:\n" +
			"  opensync sync --file-list media-files.txt --output MyProject\n" +
			"  opensync sync --files camera.mp4 recorder.wav --output MyProject\n" +
			"  opensync sync --folders CameraFolder AudioFolder --output MyProject\n\n" +
			"Export a saved project without synchronizing again:\n" +
			"  opensync export MyProject/OpenSync.opensync --output Export\n" +
			"  opensync export MyProject/OpenSync.opensync --output Export --unsynced separate-sequence\n\n" +
			"Check a Premiere import round trip:\n" +
			"  opensync audit-import Export/OpenSync.xml Premiere-roundtrip.xml --output import-audit.json\n\n" +
			"Re-evaluate saved evidence in a reversible solution revision:\n" +
			"  opensync revise MyProject/OpenSync.opensync --mode chronological\n" +
			"  opensync revise MyProject/OpenSync.opensync --reject-recording RECORDING_ID\n" +
			"Use sync --corrections path/to/revision.opensync to retain manual rejections in a fresh sync.\n\n" +
			"Caching is OFF by default. --cache explicitly retains analysis; --resume explicitly reuses it.\n" +
			"Folders are scanned recursively. Originals are never copied. Unresolved clips are appended.\n" +
			"Use sync --help or export --help for options.\n" +
			"Use accelerator --help for the optional Windows GPU review tool.\n" +
			"Research commands and benchmark remain available for development.")
		return
	case len(os.Args) >= 2 && os.Args[1] == "export":
		err = autosync.NativeExportCommand(os.Args[2:])
	case len(os.Args) >= 2 && os.Args[1] == "accelerator":
		err = acceleratorCommand(ctx, os.Args[2:])
	case len(os.Args) >= 2 && os.Args[1] == "audit-import":
		err = autosync.Run(ctx, os.Args[1:])
	case len(os.Args) >= 2 && os.Args[1] == "revise":
		err = autosync.Run(ctx, os.Args[1:])
	case len(os.Args) >= 2 && os.Args[1] == "sync":
		err = autosync.Run(ctx, os.Args[2:])
	case len(os.Args) >= 2 && os.Args[1] == "native-sync":
		err = autosync.NativeSyncCommand(ctx, os.Args[2:])
	case len(os.Args) >= 2 && os.Args[1] == "benchmark":
		err = benchmarkCommand(os.Args[2:])
	case len(os.Args) >= 2 && os.Args[1] == "distributed":
		err = distributedCommand(os.Args[2:])
	case len(os.Args) == 4 && os.Args[1] == "native-discover":
		err = autosync.NativeDiscoveryBenchmark(context.Background(), os.Args[2], os.Args[3], true)

	case len(os.Args) == 3 && os.Args[1] == "inspect":
		err = inspect(os.Args[2])

	case len(os.Args) == 3 && os.Args[1] == "solve":
		err = solveDiagnostic(os.Args[2])

	case len(os.Args) == 4 && os.Args[1] == "review-sweep":
		err = reviewSweepCommand(os.Args[2], os.Args[3])

	case len(os.Args) == 7 && os.Args[1] == "verify-holdout":
		err = verifyHoldout(os.Args[2], os.Args[3], os.Args[4], os.Args[5], os.Args[6])

	case len(os.Args) == 3 && os.Args[1] == "research-synthetic":
		err = researchSyntheticCommand(os.Args[2])

	case len(os.Args) == 6 && os.Args[1] == "research-support":
		err = researchSupportCommand(os.Args[2], os.Args[3], os.Args[4], os.Args[5])

	case len(os.Args) == 8 && os.Args[1] == "research-match":
		err = researchMatchCommand(os.Args[2], os.Args[3], os.Args[4], os.Args[5], os.Args[6], os.Args[7])

	case len(os.Args) == 5 && os.Args[1] == "measured-graph":
		err = measuredGraphCommand(os.Args[2], os.Args[3], os.Args[4])

	case len(os.Args) == 4 && os.Args[1] == "graph-triage":
		err = graphTriageCommand(os.Args[2], os.Args[3])

	case len(os.Args) == 4 && os.Args[1] == "graph-audit":
		err = graphAuditCommand(os.Args[2], os.Args[3])

	case len(os.Args) == 6 && os.Args[1] == "baseline-compare":
		err = baselineCompareCommand(os.Args[2], os.Args[3], os.Args[4], os.Args[5])

	case len(os.Args) == 5 && os.Args[1] == "audit-premiere":
		err = auditPremiere(os.Args[2], os.Args[3], os.Args[4])

	case len(os.Args) == 7 && os.Args[1] == "export-baseline-fallback":
		err = exportBaselineFallback(os.Args[2], os.Args[3], os.Args[4], os.Args[5], os.Args[6])

	case len(os.Args) == 7 && os.Args[1] == "export-full-preview":
		err = exportFullPreview(os.Args[2], os.Args[3], os.Args[4], os.Args[5], os.Args[6])

	case len(os.Args) == 5 && os.Args[1] == "import-discovery":
		err = importDiscovery(os.Args[2], os.Args[3], os.Args[4])

	case len(os.Args) == 4 && os.Args[1] == "propose-tracks":
		err = proposeTracks(os.Args[2], os.Args[3])

	case len(os.Args) == 5 && os.Args[1] == "probe":
		err = probeHypothesis(os.Args[2], os.Args[3], os.Args[4])

	case len(os.Args) == 6 && os.Args[1] == "probe-reserved":
		err = probeHypothesisScheduled(os.Args[2], os.Args[3], os.Args[4], os.Args[5], true)

	case len(os.Args) == 6 && os.Args[1] == "probe":
		err = probeHypothesisPreset(os.Args[2], os.Args[3], os.Args[4], os.Args[5])

	case len(os.Args) == 7 && os.Args[1] == "sequence-probe":
		err = sequenceBatchCommand(os.Args[2], os.Args[3], os.Args[4], os.Args[5], os.Args[6])

	case len(os.Args) == 4 && os.Args[1] == "sequence-plan":
		err = sequencePlanCommand(os.Args[2], os.Args[3])

	case len(os.Args) == 7 && os.Args[1] == "recover":
		err = recoverRecording(os.Args[2], os.Args[3], os.Args[4], os.Args[5], os.Args[6])

	case len(os.Args) == 3 && os.Args[1] == "preset":
		err = showPreset(os.Args[2])

	case len(os.Args) == 5 && os.Args[1] == "export-premiere":
		err = exportPremiere(os.Args[2], os.Args[3], os.Args[4])

	case len(os.Args) == 6 && os.Args[1] == "export-report":
		err = exportReport(os.Args[2], os.Args[3], os.Args[4], os.Args[5])

	case len(os.Args) == 7 && os.Args[1] == "export-measured":
		err = exportMeasured(
			os.Args[2], os.Args[3], os.Args[4],
			os.Args[5], os.Args[6],
		)

	default:
		fmt.Fprintln(os.Stderr,
			"Unknown command or arguments. Run opensync --help for sync/export usage.")
		os.Exit(2)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}

func inspect(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	var index map[string]CacheEntry
	if err := json.Unmarshal(data, &index); err != nil {
		return err
	}
	if len(index) == 0 {
		return fmt.Errorf("empty cache index")
	}

	keys := make([]string, 0, len(index))
	for k := range index {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var totalFrames uint64
	var totalBytes uint64
	var invalid int

	for _, id := range keys {
		e := index[id]
		info, err := audio.Inspect(e.Cache)
		if err != nil {
			fmt.Printf("INVALID %s: %v\n", id, err)
			invalid++
			continue
		}
		if info.SampleRate != 16000 ||
			info.Channels != 1 || info.Bits != 16 {
			fmt.Printf("INVALID %s: unexpected PCM format\n", id)
			invalid++
			continue
		}
		actualDuration := float64(info.Frames) /
			float64(info.SampleRate)
		delta := actualDuration - e.DurationSeconds
		if delta < -0.25 || delta > 0.25 {
			fmt.Printf("INVALID %s: duration mismatch %.3fs\n",
				id, delta)
			invalid++
			continue
		}
		totalFrames += info.Frames
		totalBytes += info.Bytes
	}

	graph := syncgraph.New()

	fmt.Println("=== OPENSYNC NATIVE CORE ===")
	fmt.Println("Cache entries:", len(index))
	fmt.Println("Valid entries:", len(index)-invalid)
	fmt.Println("Invalid entries:", invalid)
	fmt.Printf("Cached audio: %.3f GiB\n",
		float64(totalBytes)/(1024*1024*1024))
	fmt.Printf("Combined duration: %.2f hours\n",
		float64(totalFrames)/16000/3600)
	fmt.Println("Verified graph edges:", graph.Count())
	fmt.Println("Timeline: unchanged")
	fmt.Println("Source video: untouched")

	if invalid != 0 {
		return fmt.Errorf("%d cache entries failed validation", invalid)
	}
	return nil
}
