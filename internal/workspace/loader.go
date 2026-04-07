package workspace

import (
	"fmt"
	"os"
)

// ReadFile reads the file at path and returns its contents as a string.
// Returns an error wrapping the OS error if the file cannot be read.
func ReadFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("workspace: read %q: %w", path, err)
	}
	return string(data), nil
}
