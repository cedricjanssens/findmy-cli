package findmy

import (
	"fmt"
	"os"
	"path/filepath"
)

// ConfigDir is where findmy keeps its config, unix socket, pid and daemon log.
// In the deployed layout this is Apps/findmy/config, derived as "../config"
// relative to the binary (Apps/findmy/bin/findmy). Override with FINDMY_CONFIG.
// The daemon plist sets FINDMY_CONFIG explicitly so the daemon and CLI always
// agree on the socket path regardless of how either is launched.
func ConfigDir() string {
	if env := os.Getenv("FINDMY_CONFIG"); env != "" {
		return env
	}
	if exe, err := os.Executable(); err == nil {
		if resolved, e := filepath.EvalSymlinks(exe); e == nil {
			exe = resolved
		}
		return filepath.Join(filepath.Dir(exe), "..", "config")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "findmy")
}

// TmpDir is scratch space (OCR screenshots, benchmarks). Override with FINDMY_TMP.
// Defaults to the OS temp dir so tests and ad-hoc runs stay portable; the daemon
// plist sets FINDMY_TMP to <DisqueRoot>/tmp/findmy explicitly. Always created.
func TmpDir() string {
	d := os.Getenv("FINDMY_TMP")
	if d == "" {
		d = filepath.Join(os.TempDir(), "findmy")
	}
	if err := os.MkdirAll(d, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "findmy: warning: cannot create scratch dir %s: %v\n", d, err)
	}
	return d
}
