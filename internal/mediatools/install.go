package mediatools

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type asset struct {
	url, sha256 string
	size        int64
}

// Pin exact upstream versions, sizes and checksums so the app executes only
// the binaries from these reviewed archives.
var ariaAsset = asset{
	"https://github.com/aria2/aria2/releases/download/release-1.37.0/aria2-1.37.0-win-64bit-build1.zip",
	"67d015301eef0b612191212d564c5bb0a14b5b9c4796b76454276a4d28d9b288", 2475379,
}
var ffmpegAsset = asset{
	"https://github.com/GyanD/codexffmpeg/releases/download/9.1/ffmpeg-9.1-essentials_build.zip",
	"b9bbbb3acece000cbeec994f856649354e52c773807841e78908374b24d658fd", 119467219,
}

type Progress struct {
	Stage       string `json:"stage"`
	File        string `json:"file"`
	Bytes       int64  `json:"bytes"`
	Total       int64  `json:"total"`
	Rate        int64  `json:"rate"`
	ETA         int64  `json:"eta"`
	Connections int    `json:"connections"`
}

// Install downloads into a private work directory and publishes the pair only
// after its archive and both executables have passed verification.
func Install(ctx context.Context, progress func(Progress)) error {
	if Check().Ready {
		return nil
	}
	if !CanInstall() {
		return fmt.Errorf("automatic media tool setup requires Windows x64")
	}
	root, err := installRoot()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	work, err := os.MkdirTemp(root, ".setup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	return installIn(ctx, root, work, progress)
}

func installIn(ctx context.Context, root, work string, report func(Progress)) error {
	ariaZip := filepath.Join(work, "aria2.zip")
	report(Progress{Stage: "Downloading aria2c", File: "aria2.zip", Total: ariaAsset.size})
	if err := bootstrap(ctx, ariaZip, ariaAsset, report); err != nil {
		return fmt.Errorf("download aria2c: %w", err)
	}
	report(Progress{Stage: "Preparing aria2c", File: "aria2.zip", Bytes: ariaAsset.size, Total: ariaAsset.size})
	if err := extract(ctx, ariaZip, work, map[string]string{
		"aria2-1.37.0-win-64bit-build1/aria2c.exe": "aria2c.exe",
	}); err != nil {
		return fmt.Errorf("prepare aria2c: %w", err)
	}
	const file = "ffmpeg-9.1-essentials_build.zip"
	report(Progress{Stage: "Downloading FFmpeg and FFprobe", File: file, Total: ffmpegAsset.size})
	if err := downloadWithAria(ctx, filepath.Join(work, "aria2c.exe"), work, file, ffmpegAsset, report); err != nil {
		return err
	}
	report(Progress{Stage: "Verifying the FFmpeg archive", File: file, Bytes: ffmpegAsset.size, Total: ffmpegAsset.size})
	zipPath := filepath.Join(work, file)
	if err := verifyArchive(ctx, zipPath, ffmpegAsset); err != nil {
		return err
	}
	report(Progress{Stage: "Installing and checking media tools", File: file, Bytes: ffmpegAsset.size, Total: ffmpegAsset.size})
	staged := filepath.Join(work, managedVersion)
	if err := os.Mkdir(staged, 0700); err != nil {
		return err
	}
	if err := extract(ctx, zipPath, staged, map[string]string{
		"ffmpeg-9.1-essentials_build/bin/ffmpeg.exe":  "ffmpeg.exe",
		"ffmpeg-9.1-essentials_build/bin/ffprobe.exe": "ffprobe.exe",
		"ffmpeg-9.1-essentials_build/LICENSE":         "LICENSE",
	}); err != nil {
		return err
	}
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if err := checkExecutable(ctx, filepath.Join(staged, name+".exe"), name); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	destination := filepath.Join(root, managedVersion)
	if managedReady(destination) {
		return nil
	}
	if _, err := os.Stat(destination); err == nil && !managedReady(destination) {
		if err := os.Rename(destination, filepath.Join(work, "incomplete")); err != nil && !managedReady(destination) {
			return fmt.Errorf("replace incomplete media tools: %w", err)
		}
	}
	if err := os.Rename(staged, destination); err != nil && !managedReady(destination) {
		return fmt.Errorf("install media tools: %w", err)
	}
	return nil
}

func bootstrap(ctx context.Context, destination string, a asset, report func(Progress)) error {
	client := &http.Client{Timeout: 2 * time.Minute}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.url, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("upstream returned HTTP %d", response.StatusCode)
	}
	f, err := os.Create(destination)
	if err != nil {
		return err
	}
	defer f.Close()
	hash := sha256.New()
	writer := io.MultiWriter(f, hash)
	start, last := time.Now(), time.Time{}
	var written int64
	buf := make([]byte, 64<<10)
	body := io.LimitReader(response.Body, a.size+1)
	for {
		n, readErr := body.Read(buf)
		if n > 0 {
			if _, err := writer.Write(buf[:n]); err != nil {
				return err
			}
			written += int64(n)
			if time.Since(last) >= 200*time.Millisecond || written == a.size {
				rate := int64(float64(written) / max(time.Since(start).Seconds(), .001))
				report(downloadProgress("Downloading aria2c", "aria2.zip", written, a.size, rate, 1))
				last = time.Now()
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if written != a.size || hex.EncodeToString(hash.Sum(nil)) != a.sha256 {
		return fmt.Errorf("archive size or SHA-256 did not match the pinned release")
	}
	return f.Close()
}

type contextReader struct {
	ctx context.Context
	io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

func verifyArchive(ctx context.Context, path string, a asset) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sum := sha256.New()
	n, err := io.Copy(sum, io.LimitReader(contextReader{ctx, f}, a.size+1))
	if err != nil {
		return err
	}
	if n != a.size || hex.EncodeToString(sum.Sum(nil)) != a.sha256 {
		return fmt.Errorf("FFmpeg archive size or SHA-256 did not match the pinned release")
	}
	return nil
}

func extract(ctx context.Context, archive, dst string, wanted map[string]string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	found := 0
	for _, entry := range z.File {
		name, ok := wanted[entry.Name]
		if !ok {
			continue
		}
		if !entry.Mode().IsRegular() || entry.UncompressedSize64 > 200<<20 || filepath.Base(name) != name {
			return fmt.Errorf("invalid archive entry %s", entry.Name)
		}
		in, err := entry.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(filepath.Join(dst, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if err != nil {
			in.Close()
			return err
		}
		_, copyErr := io.Copy(out, contextReader{ctx, in})
		in.Close()
		closeErr := out.Close()
		if err := errors.Join(copyErr, closeErr); err != nil {
			return err
		}
		found++
	}
	if found != len(wanted) {
		return fmt.Errorf("archive was missing required files")
	}
	return nil
}

func checkExecutable(ctx context.Context, path, name string) error {
	limited, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(limited, path, "-version")
	hideProcess(cmd)
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("check %s: %w", name, err)
	}
	if !strings.HasPrefix(string(output), name+" version ") {
		return fmt.Errorf("unexpected version output from %s", name)
	}
	return nil
}
