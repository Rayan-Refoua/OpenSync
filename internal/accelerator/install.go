package accelerator

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const version = "0.1.0"
const asset = "OpenSync-Accelerator-0.1.0-windows-x64.zip"

var release = bundle{
	url:  "https://github.com/Rayan-Refoua/OpenSync/releases/download/accelerator-v0.1.0/" + asset,
	size: 317581993, sha256: "e6ecc1ec74c37f72e331e3953fc4f85d968eb5cb947f9824cffb49658d137313",
}

type bundle struct {
	url, sha256 string
	size        int64
}

var members = []string{
	"opensync-neural.exe", "fingerprint.onnx", "onnxruntime.dll", "onnxruntime_providers_shared.dll", "DirectML.dll",
	"licenses/LAION-Apache-2.0.txt", "licenses/ONNXRuntime-LICENSE.txt", "licenses/ONNXRuntime-ThirdPartyNotices.txt",
	"licenses/DirectML-LICENSE.txt", "licenses/DirectML-LICENSE-CODE.txt", "licenses/DirectML-ThirdPartyNotices.txt",
	"licenses/OpenSync-LICENSE", "licenses/NOTICE.txt",
}

type Status struct {
	Supported bool   `json:"supported"`
	Installed bool   `json:"installed"`
	Version   string `json:"version"`
	Bytes     int64  `json:"downloadBytes"`
	Folder    string `json:"folder,omitempty"`
}

func Current() (Status, error) {
	s := Status{Supported: runtime.GOOS == "windows" && runtime.GOARCH == "amd64", Version: version, Bytes: release.size}
	if !s.Supported {
		return s, nil
	}
	root, err := os.UserCacheDir()
	if err != nil {
		return s, err
	}
	s.Folder = filepath.Join(root, "OpenSync", "Accelerator", version)
	s.Installed = installed(s.Folder, release.sha256)
	return s, nil
}

func installed(path, digest string) bool {
	manifest, err := os.ReadFile(filepath.Join(path, ".verified"))
	if err != nil || string(manifest) != digest {
		return false
	}
	for _, name := range members {
		f, err := os.Lstat(filepath.Join(path, filepath.FromSlash(name)))
		if err != nil || !f.Mode().IsRegular() || f.Size() == 0 {
			return false
		}
	}
	return true
}

func Install(ctx context.Context) (Status, error) {
	s, err := Current()
	if err != nil || s.Installed {
		return s, err
	}
	if !s.Supported {
		return s, fmt.Errorf("the optional accelerator requires Windows x64")
	}
	if err := install(ctx, s.Folder, release); err != nil {
		return s, err
	}
	s.Installed = true
	return s, nil
}

func install(ctx context.Context, path string, b bundle) error {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	scratch, err := os.MkdirTemp(parent, ".download-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	archive := filepath.Join(scratch, asset)
	if err := download(ctx, archive, b); err != nil {
		return err
	}
	staging := filepath.Join(scratch, "resource")
	if err := unpack(archive, staging); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(staging, ".verified"), []byte(b.sha256), 0600); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(staging, path); err != nil && !installed(path, b.sha256) {
		return fmt.Errorf("install accelerator in %s: %w", path, err)
	}
	return nil
}

func download(ctx context.Context, path string, b bundle) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.url, nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 30 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("accelerator download returned %s", resp.Status)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	n, readErr := io.Copy(io.MultiWriter(f, hash), io.LimitReader(resp.Body, b.size+1))
	closeErr := f.Close()
	if readErr != nil {
		return readErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n != b.size || hex.EncodeToString(hash.Sum(nil)) != b.sha256 {
		return fmt.Errorf("downloaded accelerator failed its size or SHA-256 check")
	}
	return nil
}

func unpack(path, destination string) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	allowed := make(map[string]bool, len(members))
	for _, name := range members {
		allowed[name] = true
	}
	if len(z.File) != len(allowed) {
		return fmt.Errorf("unexpected accelerator archive contents")
	}
	var total uint64
	for _, f := range z.File {
		if !allowed[f.Name] || !f.Mode().IsRegular() || f.UncompressedSize64 == 0 ||
			f.UncompressedSize64 > (400<<20)-total {
			return fmt.Errorf("invalid accelerator file %q", f.Name)
		}
		delete(allowed, f.Name)
		total += f.UncompressedSize64
		name := filepath.Join(destination, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			return err
		}
		if err := extract(f, name); err != nil {
			return err
		}
	}
	return nil
}

func extract(f *zip.File, path string) error {
	src, err := f.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(dst, io.LimitReader(src, int64(f.UncompressedSize64)+1))
	closeErr := dst.Close()
	if copyErr != nil {
		return copyErr
	}
	if n != int64(f.UncompressedSize64) {
		return fmt.Errorf("invalid expanded size for %s", strings.TrimSpace(f.Name))
	}
	return closeErr
}
