//go:build darwin

package xasr

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// RuntimeLibraryDir locates libsherpa-onnx-c-api.dylib and libonnxruntime.dylib.
// Inside a packaged .app bundle, only Contents/Resources/sherpa is trusted.
// During unit tests or source builds, GOVOICE_SHERPA_LIB_DIR or build/cache is used.
func RuntimeLibraryDir() (string, error) {
	exe, err := os.Executable()
	if err == nil && filepath.Base(filepath.Dir(exe)) == "MacOS" {
		dir := filepath.Join(filepath.Dir(exe), "..", "Resources", "sherpa")
		if hasSherpaDylibs(dir) {
			return dir, nil
		}
		return "", fmt.Errorf("%w: bundled dylibs missing in %s", ErrRuntimeUnavailable, dir)
	}
	if env := strings.TrimSpace(os.Getenv("GOVOICE_SHERPA_LIB_DIR")); env != "" {
		if hasSherpaDylibs(env) {
			return env, nil
		}
	}
	var roots []string
	if _, file, _, ok := runtime.Caller(0); ok && filepath.IsAbs(file) {
		roots = append(roots, filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..")))
	}
	if wd, wdErr := os.Getwd(); wdErr == nil {
		for dir := wd; ; {
			roots = append(roots, dir, filepath.Join(dir, "gui"))
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	for _, guiRoot := range roots {
		for _, candidate := range []string{
			filepath.Join(guiRoot, "resources", "sherpa"),
			filepath.Join(guiRoot, "build", "cache", "sherpa-onnx-v2.0.4-osx-arm64", "lib"),
		} {
			if hasSherpaDylibs(candidate) {
				return candidate, nil
			}
		}
	}
	return "", ErrRuntimeUnavailable
}

func hasSherpaDylibs(dir string) bool {
	for _, name := range []string{"libsherpa-onnx-c-api.dylib", "libonnxruntime.dylib"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return false
		}
	}
	return true
}
