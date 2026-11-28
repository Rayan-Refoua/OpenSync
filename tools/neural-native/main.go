//go:build windows && cgo && neuralresearch

// Research runner for the optional ONNX fingerprint model. It loads the
// explicitly selected CPU runtime dynamically and works with prepared WAVs.
package main

/*
#cgo windows LDFLAGS: -lpsapi
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <psapi.h>
#include <stdlib.h>
#include <stdio.h>
#include <string.h>
#include "onnxruntime_c_api.h"

typedef struct {
	HMODULE dll;
	const OrtApi *api;
	OrtEnv *env;
	OrtSession *session;
	OrtMemoryInfo *memory;
	char error[512];
} Inference;

static int check(Inference *n, OrtStatus *status) {
	if (!status) return 1;
	snprintf(n->error, sizeof(n->error), "%s", n->api->GetErrorMessage(status));
	n->api->ReleaseStatus(status);
	return 0;
}

static int enable_directml(Inference *n, OrtSessionOptions *options, int adapter) {
	OrtStatus *(ORT_API_CALL *append)(OrtSessionOptions *, int) =
		(void*)GetProcAddress(n->dll, "OrtSessionOptionsAppendExecutionProvider_DML");
	if (!append) {
		snprintf(n->error, sizeof(n->error), "selected runtime has no DirectML provider");
		return 0;
	}
	return check(n, n->api->DisableMemPattern(options)) &&
		check(n, n->api->SetSessionExecutionMode(options, ORT_SEQUENTIAL)) &&
		check(n, append(options, adapter));
}

static Inference *open_model(const wchar_t *dll, const wchar_t *model, int threads, int adapter) {
	Inference *n = calloc(1, sizeof(*n));
	if (!n) return NULL;
	n->dll = LoadLibraryExW(dll, NULL, LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR | LOAD_LIBRARY_SEARCH_DEFAULT_DIRS);
	if (!n->dll) {
		snprintf(n->error, sizeof(n->error), "LoadLibraryExW failed with %lu", GetLastError());
		return n;
	}
	const OrtApiBase *(ORT_API_CALL *get_base)(void) = (void*)GetProcAddress(n->dll, "OrtGetApiBase");
	if (!get_base || !(n->api = get_base()->GetApi(ORT_API_VERSION))) {
		snprintf(n->error, sizeof(n->error), "incompatible ONNX Runtime API %d", ORT_API_VERSION);
		return n;
	}
	OrtSessionOptions *options = NULL;
	if (check(n, n->api->CreateEnv(ORT_LOGGING_LEVEL_WARNING, "opensync-research", &n->env)) &&
	    check(n, n->api->CreateSessionOptions(&options)) &&
	    check(n, n->api->SetIntraOpNumThreads(options, threads)) &&
	    check(n, n->api->SetSessionGraphOptimizationLevel(options, ORT_ENABLE_ALL)) &&
	    (adapter < 0 || enable_directml(n, options, adapter)) &&
	    check(n, n->api->CreateSession(n->env, model, options, &n->session))) {
		check(n, n->api->CreateCpuMemoryInfo(OrtArenaAllocator, OrtMemTypeDefault, &n->memory));
	}
	if (options) n->api->ReleaseSessionOptions(options);
	return n;
}

static int embed(Inference *n, float *pcm, float *result, int batch) {
	int64_t audio_shape[2] = {batch, 16000};
	int64_t embedding_shape[2] = {batch, 128};
	const char *input = "audio", *output = "embedding";
	OrtValue *x = NULL, *y = NULL;
	int ok = check(n, n->api->CreateTensorWithDataAsOrtValue(n->memory, pcm,
		batch * 16000 * sizeof(float), audio_shape, 2, ONNX_TENSOR_ELEMENT_DATA_TYPE_FLOAT, &x)) &&
		check(n, n->api->CreateTensorWithDataAsOrtValue(n->memory, result,
		batch * 128 * sizeof(float), embedding_shape, 2, ONNX_TENSOR_ELEMENT_DATA_TYPE_FLOAT, &y)) &&
		check(n, n->api->Run(n->session, NULL, &input, (const OrtValue* const*)&x, 1, &output, 1, &y));
	if (y) n->api->ReleaseValue(y);
	if (x) n->api->ReleaseValue(x);
	return ok;
}

static void close_model(Inference *n) {
	if (n->memory) n->api->ReleaseMemoryInfo(n->memory);
	if (n->session) n->api->ReleaseSession(n->session);
	if (n->env) n->api->ReleaseEnv(n->env);
	if (n->dll) FreeLibrary(n->dll);
	free(n);
}

static size_t peak_memory(void) {
	PROCESS_MEMORY_COUNTERS counters;
	if (!GetProcessMemoryInfo(GetCurrentProcess(), &counters, sizeof(counters))) return 0;
	return counters.PeakWorkingSetSize;
}
*/
import "C"

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"opensync/internal/audio"
)

type source struct {
	Path   string  `json:"path"`
	Output string  `json:"output"`
	Hop    float64 `json:"hop"`
	Limit  float64 `json:"limit"`
}

type measurement struct {
	Path     string  `json:"path"`
	Windows  int     `json:"windows"`
	Read     float64 `json:"pcm_seconds"`
	Infer    float64 `json:"inference_seconds"`
	Duration float64 `json:"total_seconds"`
}

func absoluteUTF16(path string) ([]uint16, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	return syscall.UTF16FromString(path)
}

func run() error {
	library := flag.String("runtime", "", "explicit path to the native ONNX Runtime DLL")
	model := flag.String("model", "", "explicit path to the ONNX fingerprint model")
	manifest := flag.String("inputs", "", "JSON array of input WAV, hop, limit and output paths")
	threads := flag.Int("threads", 4, "CPU inference threads")
	batch := flag.Int("batch", 32, "embedding batch size")
	adapter := flag.Int("dml-adapter", -1, "DXGI adapter index, or -1 for CPU")
	ffmpeg := flag.String("stream-ffmpeg", "", "stream original media with this FFmpeg executable, at a 1-second hop")
	flag.Parse()
	if *library == "" || *model == "" || *manifest == "" || *threads < 1 || *batch < 1 || *batch > 256 {
		return errors.New("runtime, model, inputs, positive threads and batch 1–256 are required")
	}
	dll, err := absoluteUTF16(*library)
	if err != nil {
		return err
	}
	weights, err := absoluteUTF16(*model)
	if err != nil {
		return err
	}
	body, err := os.ReadFile(*manifest)
	if err != nil {
		return err
	}
	var files []source
	if err := json.Unmarshal(body, &files); err != nil {
		return err
	}
	start := time.Now()
	n := C.open_model((*C.wchar_t)(unsafe.Pointer(&dll[0])), (*C.wchar_t)(unsafe.Pointer(&weights[0])), C.int(*threads), C.int(*adapter))
	if n == nil {
		return errors.New("unable to allocate inference session")
	}
	defer C.close_model(n)
	if n.memory == nil {
		return errors.New(C.GoString(&n.error[0]))
	}
	load := time.Since(start).Seconds()
	metrics := make([]measurement, 0, len(files))
	for _, file := range files {
		var row measurement
		var err error
		if *ffmpeg != "" {
			row, err = extractStream(n, file, *batch, *ffmpeg)
		} else {
			row, err = extract(n, file, *batch)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", file.Path, err)
		}
		metrics = append(metrics, row)
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"load_seconds": load, "total_seconds": time.Since(start).Seconds(),
		"peak_working_set_bytes": uint64(C.peak_memory()),
		"threads":                *threads, "batch": *batch, "dml_adapter": *adapter, "measurements": metrics})
}

func infer(n *C.Inference, input, output []float32, size int) error {
	if C.embed(n, (*C.float)(unsafe.Pointer(&input[0])), (*C.float)(unsafe.Pointer(&output[0])), C.int(size)) == 0 {
		return errors.New(C.GoString(&n.error[0]))
	}
	runtime.KeepAlive(input)
	runtime.KeepAlive(output)
	return nil
}

func extractStream(n *C.Inference, file source, batch int, ffmpeg string) (measurement, error) {
	result := measurement{Path: file.Path}
	if file.Hop != 1 || file.Limit != 0 || file.Output == "" {
		return result, errors.New("streamed indexing requires a one-second hop, no limit and an output")
	}
	start := time.Now()
	dst, err := os.OpenFile(file.Output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return result, err
	}
	defer dst.Close()
	cmd := exec.Command(ffmpeg, "-nostdin", "-v", "error", "-threads", "1", "-i", file.Path,
		"-map", "0:a:0", "-vn", "-ac", "1", "-ar", "16000", "-f", "s16le", "-")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.Stderr = os.Stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return result, err
	}
	if err := cmd.Start(); err != nil {
		return result, err
	}
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	pcm := make([]byte, batch*16000*2)
	input := make([]float32, batch*16000)
	output := make([]float32, batch*128)
	for {
		readStart := time.Now()
		nBytes, readErr := io.ReadFull(pipe, pcm)
		if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
			return result, readErr
		}
		size := nBytes / (16000 * 2)
		for i := 0; i < size*16000; i++ {
			input[i] = float32(int16(binary.LittleEndian.Uint16(pcm[2*i:]))) / 32768
		}
		result.Read += time.Since(readStart).Seconds()
		if size > 0 {
			t := time.Now()
			if err := infer(n, input, output, size); err != nil {
				return result, err
			}
			result.Infer += time.Since(t).Seconds()
			if err := binary.Write(dst, binary.LittleEndian, output[:size*128]); err != nil {
				return result, err
			}
			result.Windows += size
		}
		if readErr != nil {
			break
		}
	}
	result.Duration = time.Since(start).Seconds()
	if err := cmd.Wait(); err != nil {
		return result, err
	}
	return result, dst.Close()
}

func extract(n *C.Inference, file source, batch int) (measurement, error) {
	start := time.Now()
	result := measurement{Path: file.Path}
	step := int64(file.Hop*16000 + .5)
	if step <= 0 || file.Output == "" || file.Limit < 0 {
		return result, errors.New("positive hop and output are required")
	}
	r, err := audio.Open(file.Path)
	if err != nil {
		return result, err
	}
	defer r.Close()
	frames := r.Frames()
	if file.Limit > 0 {
		frames = min(frames, int64(file.Limit*16000))
	}
	if frames < 16000 {
		return result, errors.New("at least one second of audio is required")
	}
	count := int((frames-16000)/step) + 1
	dst, err := os.OpenFile(file.Output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return result, err
	}
	defer dst.Close()
	input := make([]float32, batch*16000)
	output := make([]float32, batch*128)
	for i := 0; i < count; i += batch {
		size := min(batch, count-i)
		readStart := time.Now()
		pcm, err := r.ReadFrames(int64(i)*step, int64(size-1)*step+16000)
		if err != nil {
			return result, err
		}
		for j := 0; j < size; j++ {
			first := int64(j) * step
			for k, sample := range pcm[first : first+16000] {
				input[j*16000+k] = float32(sample) / 32768
			}
		}
		result.Read += time.Since(readStart).Seconds()
		inferenceStart := time.Now()
		if err := infer(n, input, output, size); err != nil {
			return result, err
		}
		result.Infer += time.Since(inferenceStart).Seconds()
		if err := binary.Write(dst, binary.LittleEndian, output[:size*128]); err != nil {
			return result, err
		}
	}
	result.Windows = count
	result.Duration = time.Since(start).Seconds()
	return result, dst.Close()
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
