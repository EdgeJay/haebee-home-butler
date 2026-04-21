package memory

import (
	_ "embed"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

//go:embed templates/SOUL.md
var embeddedSOUL string

//go:embed templates/AGENTS.md
var embeddedAGENTS string

//go:embed templates/IDENTITY.md
var embeddedIDENTITY string

// WorkspaceConfig holds the three parsed workspace entities. It is created once
// at startup and is safe for concurrent read access without locks.
type WorkspaceConfig struct {
	Soul       AgentSoul
	Procedures AgentProcedures
	Identity   AgentIdentity
}

type workspaceFile struct {
	filename string
	embedded string
}

// Load reads SOUL.md, AGENTS.md, and IDENTITY.md from workspaceDir, parses
// them into typed structs, and returns a populated WorkspaceConfig.
//
// For each file:
//   - Missing: the embedded template is copied to disk, then parsed.
//   - Empty/whitespace: the embedded template is parsed in-memory (file not overwritten).
//   - Present: the file is read from disk and parsed.
//
// An error is returned only on unrecoverable IO failures (e.g. cannot write template).
func Load(workspaceDir string, logger *slog.Logger) (WorkspaceConfig, error) {
	files := []workspaceFile{
		{"SOUL.md", embeddedSOUL},
		{"AGENTS.md", embeddedAGENTS},
		{"IDENTITY.md", embeddedIDENTITY},
	}

	contents := make(map[string]string, len(files))
	for _, f := range files {
		path := filepath.Join(workspaceDir, f.filename)
		content, status, err := loadFile(path, f.embedded)
		if err != nil {
			return WorkspaceConfig{}, fmt.Errorf("memory.Loader: %w", err)
		}
		logLoad(logger, path, status)
		contents[f.filename] = content
	}

	return WorkspaceConfig{
		Soul:       parseSoul(contents["SOUL.md"]),
		Procedures: parseAgentProcedures(contents["AGENTS.md"]),
		Identity:   parseIdentity(contents["IDENTITY.md"]),
	}, nil
}

// loadFile returns the file content to parse and a status string.
// On missing file: copies embedded template to disk, returns template content.
// On empty file: returns embedded template content without touching disk.
// On normal file: returns disk content.
func loadFile(path, embedded string) (content, status string, err error) {
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		if !os.IsNotExist(readErr) {
			return "", "", fmt.Errorf("read %q: %w", path, readErr)
		}
		// File missing — copy template to disk.
		if writeErr := os.WriteFile(path, []byte(embedded), 0o644); writeErr != nil {
			return "", "", fmt.Errorf("write template %q: %w", path, writeErr)
		}
		return embedded, "created_from_template", nil
	}

	if strings.TrimSpace(string(data)) == "" {
		return embedded, "fallback_to_default", nil
	}

	return string(data), "loaded_from_disk", nil
}

func logLoad(logger *slog.Logger, path, status string) {
	attrs := []any{
		slog.String("component", "memory.Loader"),
		slog.String("file", path),
		slog.String("status", status),
	}
	if status == "loaded_from_disk" {
		logger.Info("workspace file loaded", attrs...)
	} else {
		logger.Warn("workspace file not ready; using template", attrs...)
	}
}
