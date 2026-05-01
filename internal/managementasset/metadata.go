package managementasset

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const PanelMetadataFileName = "panel-meta.json"

// PanelMetadata describes the management panel currently present on disk.
// It lets update checks compare the actual served UI instead of stale binary build info.
type PanelMetadata struct {
	Version    string `json:"version"`
	Ref        string `json:"ref"`
	Commit     string `json:"commit"`
	Repository string `json:"repository"`
	BuildDate  string `json:"build_date"`
}

// ResolvePanelDir returns the directory containing the SPA panel (manage.html + assets/).
func ResolvePanelDir(configFilePath string) string {
	return resolvePanelDirForTesting(configFilePath, os.Executable)
}

// resolvePanelDirForTesting returns the directory containing the SPA panel using the provided executable resolver.
// It is an internal helper kept parameterized only to support deterministic tests.
func resolvePanelDirForTesting(configFilePath string, executableResolver func() (string, error)) string {
	if override := strings.TrimSpace(os.Getenv("MANAGEMENT_PANEL_DIR")); override != "" {
		if info, err := os.Stat(override); err == nil && info.IsDir() {
			return override
		}
	}

	candidates := []string{
		"/home/web/html/cliproxy-panel",
	}
	candidates = append(candidates, preferredPanelDirs(configFilePath, executableResolver)...)

	for _, dir := range candidates {
		manageHTML := filepath.Join(dir, "manage.html")
		if _, err := os.Stat(manageHTML); err == nil {
			return dir
		}
	}
	return ""
}

// preferredPanelDirs returns local directories that should be checked first for bundled panel assets.
func preferredPanelDirs(configFilePath string, executableResolver func() (string, error)) []string {
	var candidates []string
	seen := make(map[string]struct{})

	add := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		cleaned := filepath.Clean(path)
		if _, ok := seen[cleaned]; ok {
			return
		}
		seen[cleaned] = struct{}{}
		candidates = append(candidates, cleaned)
	}

	trimmedConfigPath := strings.TrimSpace(configFilePath)
	if trimmedConfigPath != "" {
		base := trimmedConfigPath
		if info, err := os.Stat(trimmedConfigPath); err == nil && !info.IsDir() {
			base = filepath.Dir(trimmedConfigPath)
		}
		add(base)
		add(filepath.Join(base, "panel"))
	}

	if executableDir := currentExecutableDirForTesting(executableResolver); executableDir != "" {
		add(executableDir)
		add(filepath.Join(executableDir, "panel"))
	}

	if wd, err := os.Getwd(); err == nil {
		add(wd)
		add(filepath.Join(wd, "panel"))
	}

	if staticDir := StaticDir(configFilePath); staticDir != "" {
		add(staticDir)
	}

	return candidates
}

// currentExecutableDirForTesting returns the directory of the currently running executable.
// It is kept parameterized only so tests can inject a deterministic executable location.
func currentExecutableDirForTesting(executableResolver func() (string, error)) string {
	if executableResolver == nil {
		executableResolver = os.Executable
	}
	executable, err := executableResolver()
	if err != nil {
		return ""
	}
	return filepath.Dir(executable)
}

func ReadPanelMetadata(panelDir string) (PanelMetadata, bool) {
	panelDir = strings.TrimSpace(panelDir)
	if panelDir == "" {
		return PanelMetadata{}, false
	}

	data, err := os.ReadFile(filepath.Join(panelDir, PanelMetadataFileName))
	if err != nil {
		return PanelMetadata{}, false
	}

	var meta PanelMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		return PanelMetadata{}, false
	}
	meta.Version = strings.TrimSpace(meta.Version)
	meta.Ref = strings.TrimSpace(meta.Ref)
	meta.Commit = strings.TrimSpace(meta.Commit)
	meta.Repository = strings.TrimSpace(meta.Repository)
	meta.BuildDate = strings.TrimSpace(meta.BuildDate)
	return meta, meta.Version != "" || meta.Commit != ""
}

func CurrentPanelMetadata(configFilePath string) (PanelMetadata, bool) {
	return ReadPanelMetadata(ResolvePanelDir(configFilePath))
}
