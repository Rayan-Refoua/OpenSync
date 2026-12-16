// Package mediatools resolves the same media executables for the GUI and CLI.
package mediatools

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const managedVersion = "ffmpeg-9.1"

func installRoot() (string, error) {
	root := os.Getenv("LOCALAPPDATA")
	if root == "" {
		var err error
		root, err = os.UserCacheDir()
		if err != nil {
			return "", err
		}
	}
	return filepath.Join(root, "OpenSync", "media-tools"), nil
}

func CanInstall() bool { return runtime.GOOS == "windows" && runtime.GOARCH == "amd64" }

func Find(name string) (string, error) {
	if exe, err := os.Executable(); err == nil {
		for _, suffix := range []string{".exe", ""} {
			path := filepath.Join(filepath.Dir(exe), "runtime", "bin", name+suffix)
			if regularFile(path) {
				return path, nil
			}
		}
	}
	if CanInstall() {
		if root, err := installRoot(); err == nil {
			managed := filepath.Join(root, managedVersion)
			if managedReady(managed) {
				return filepath.Join(managed, name+".exe"), nil
			}
		}
	}
	return exec.LookPath(name)
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

func managedReady(dir string) bool {
	return regularFile(filepath.Join(dir, "ffmpeg.exe")) && regularFile(filepath.Join(dir, "ffprobe.exe"))
}

type Availability struct {
	FFmpeg    string `json:"ffmpeg"`
	FFprobe   string `json:"ffprobe"`
	Supported bool   `json:"supported"`
	Ready     bool   `json:"ready"`
}

func Check() Availability {
	mpeg, _ := Find("ffmpeg")
	probe, _ := Find("ffprobe")
	return Availability{FFmpeg: mpeg, FFprobe: probe, Supported: CanInstall(), Ready: mpeg != "" && probe != ""}
}
