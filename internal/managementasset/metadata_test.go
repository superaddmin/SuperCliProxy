package managementasset

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePanelDirPrefersBundledPanelNearExecutable(t *testing.T) {
	t.Setenv("MANAGEMENT_PANEL_DIR", "")
	t.Setenv("MANAGEMENT_STATIC_PATH", "")
	t.Setenv("WRITABLE_PATH", "")
	t.Setenv("writable_path", "")

	originalExecutablePath := executablePath
	t.Cleanup(func() {
		executablePath = originalExecutablePath
	})

	root := t.TempDir()
	executableDir := filepath.Join(root, "bundle")
	panelDir := filepath.Join(executableDir, "panel")
	staticDir := filepath.Join(root, "static")
	configPath := filepath.Join(root, "config.yaml")

	if err := os.MkdirAll(panelDir, 0o755); err != nil {
		t.Fatalf("mkdir panel dir: %v", err)
	}
	if err := os.MkdirAll(staticDir, 0o755); err != nil {
		t.Fatalf("mkdir static dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(panelDir, "manage.html"), []byte("bundled"), 0o644); err != nil {
		t.Fatalf("write bundled manage.html: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "manage.html"), []byte("static"), 0o644); err != nil {
		t.Fatalf("write static manage.html: %v", err)
	}
	if err := os.WriteFile(configPath, []byte("port: 8317\n"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	executablePath = func() (string, error) {
		return filepath.Join(executableDir, "super-cliproxy-api.exe"), nil
	}

	resolved := ResolvePanelDir(configPath)
	if resolved != panelDir {
		t.Fatalf("ResolvePanelDir() = %q, want %q", resolved, panelDir)
	}
}
