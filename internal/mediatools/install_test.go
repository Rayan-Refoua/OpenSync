package mediatools

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAriaProgressSplitAcrossWrites(t *testing.T) {
	var updates []Progress
	w := &ariaProgress{file: "ffmpeg.zip", total: 119467219, report: func(p Progress) {
		updates = append(updates, p)
	}}
	for _, s := range []string{"notice\n\r[#123abc 157", "28640B/119467219B(13%) CN:4 DL:5242880B ETA:19s]\r",
		"[#123abc 15728640B/119467219B(13%) CN:2 DL:0B]\n"} {
		if n, err := w.Write([]byte(s)); n != len(s) || err != nil {
			t.Fatalf("write: %d %v", n, err)
		}
	}
	if len(updates) != 2 || updates[0].Bytes != 15728640 || updates[0].Rate != 5242880 ||
		updates[0].Connections != 4 || updates[0].ETA != 20 || updates[1].ETA != 0 {
		t.Fatalf("unexpected progress: %+v", updates)
	}
}

func TestExtractOnlyAllowedFiles(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "fixture.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, name := range []string{"release/bin/ffmpeg.exe", "../outside.exe"} {
		entry, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte("fixture")); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := extract(context.Background(), path, root, map[string]string{"release/bin/ffmpeg.exe": "ffmpeg.exe"}); err != nil {
		t.Fatal(err)
	}
	if !regularFile(filepath.Join(root, "ffmpeg.exe")) || regularFile(filepath.Join(root, "..", "outside.exe")) {
		t.Fatal("extraction did not respect the allowlist")
	}
	if err := verifyArchive(context.Background(), path, ffmpegAsset); err == nil {
		t.Fatal("unverified archive accepted")
	}
}

func TestInstallFromUpstream(t *testing.T) {
	if !CanInstall() || os.Getenv("OPENSYNC_MEDIA_SETUP_INTEGRATION") != "1" {
		t.Skip("set OPENSYNC_MEDIA_SETUP_INTEGRATION=1 on Windows for the upstream download test")
	}
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("PATH", filepath.Join(os.Getenv("SystemRoot"), "System32"))
	if Check().Ready {
		t.Fatal("test requires no preinstalled media tools")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	stages := map[string]bool{}
	var transferred int64
	err := Install(ctx, func(p Progress) {
		stages[p.Stage] = true
		if p.Stage == "Downloading FFmpeg and FFprobe" {
			transferred = max(transferred, p.Bytes)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	result := Check()
	if !result.Ready || !strings.HasPrefix(result.FFmpeg, os.Getenv("LOCALAPPDATA")) ||
		!strings.HasPrefix(result.FFprobe, os.Getenv("LOCALAPPDATA")) {
		t.Fatalf("managed tools not resolved: %+v", result)
	}
	if transferred <= 0 || !stages["Verifying the FFmpeg archive"] || !stages["Installing and checking media tools"] {
		t.Fatalf("missing live upstream progress: %d bytes, %+v", transferred, stages)
	}
	t.Logf("aria2c reported %d of %d bytes before completion; both tools installed", transferred, ffmpegAsset.size)
}
