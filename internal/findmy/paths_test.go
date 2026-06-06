package findmy

import (
	"path/filepath"
	"testing"
)

func TestConfigDirHonorsEnv(t *testing.T) {
	t.Setenv("FINDMY_CONFIG", "/tmp/cfg-xyz")
	if got := ConfigDir(); got != "/tmp/cfg-xyz" {
		t.Fatalf("ConfigDir() = %q, want /tmp/cfg-xyz", got)
	}
}

func TestTmpDirHonorsEnv(t *testing.T) {
	dir := t.TempDir()
	want := filepath.Join(dir, "scratch")
	t.Setenv("FINDMY_TMP", want)
	if got := TmpDir(); got != want {
		t.Fatalf("TmpDir() = %q, want %q", got, want)
	}
}

func TestTmpDirDefaultIsCreated(t *testing.T) {
	t.Setenv("FINDMY_TMP", "")
	if got := TmpDir(); got == "" {
		t.Fatal("TmpDir() returned empty default")
	}
}
