package mediatools

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
)

var ariaReadout = regexp.MustCompile(`\[#\w+\s+(\d+)B/(\d+)B\(\d+%\)\s+CN:(\d+)(?:\s+DL:(\d+)B)?[^\]]*\]`)

func downloadProgress(stage, file string, completed, total, rate int64, connections int) Progress {
	p := Progress{Stage: stage, File: file, Bytes: min(completed, total), Total: total, Rate: rate, Connections: connections}
	if rate > 0 && p.Bytes < total {
		p.ETA = (total - p.Bytes + rate - 1) / rate
	}
	return p
}

func downloadWithAria(ctx context.Context, aria, dir, file string, a asset, report func(Progress)) error {
	cmd := exec.CommandContext(ctx, aria,
		"--no-conf=true", "--no-netrc=true", "--enable-rpc=false", "--check-certificate=true",
		"--auto-file-renaming=false", "--allow-overwrite=true", "--file-allocation=none",
		"--max-tries=4", "--retry-wait=2", "--connect-timeout=15", "--timeout=30",
		"--split=4", "--max-connection-per-server=4", "--min-split-size=8M",
		"--human-readable=false", "--show-console-readout=true", "--truncate-console-readout=false",
		"--enable-color=false", "--summary-interval=0", "--download-result=hide", "--console-log-level=warn",
		"--dir="+dir, "--out="+file, a.url)
	hideProcess(cmd)
	readout := &ariaProgress{file: file, total: a.size, report: report}
	cmd.Stdout = readout
	cmd.Stderr = readout
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("aria2c could not download FFmpeg: %w", err)
	}
	return nil
}

type ariaProgress struct {
	file   string
	total  int64
	report func(Progress)
	line   []byte
}

func (w *ariaProgress) Write(data []byte) (int, error) {
	n := len(data)
	for len(data) > 0 {
		end := bytes.IndexAny(data, "\r\n")
		if end < 0 {
			w.line = append(w.line, data[:min(len(data), max(0, 4096-len(w.line)))]...)
			break
		}
		w.line = append(w.line, data[:min(end, max(0, 4096-len(w.line)))]...)
		if m := ariaReadout.FindSubmatch(w.line); m != nil {
			number := func(s []byte) int64 {
				v, _ := strconv.ParseInt(string(s), 10, 64)
				return v
			}
			if number(m[2]) == w.total {
				w.report(downloadProgress("Downloading FFmpeg and FFprobe", w.file, number(m[1]), w.total, number(m[4]), int(number(m[3]))))
			}
		}
		w.line = w.line[:0]
		data = data[end+1:]
	}
	return n, nil
}
