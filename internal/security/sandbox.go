package security

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ValidateWorkDir checks that dir is contained within one of the allowed
// directories. It resolves symlinks in both dir and allowedDirs before
// comparison.
func ValidateWorkDir(dir string, allowedDirs []string) error {
	resolved, err := resolveDir(dir)
	if err != nil {
		return fmt.Errorf("resolving work dir %q: %w", dir, err)
	}

	for _, allowed := range allowedDirs {
		allowedResolved, err := resolveDir(allowed)
		if err != nil {
			// Skip unresolvable allowed dirs (may not exist yet).
			continue
		}
		if isSubpath(resolved, allowedResolved) {
			return nil
		}
	}

	return fmt.Errorf("work dir %q is not within any allowed directory", dir)
}

// resolveDir expands ~ and resolves symlinks for a directory path.
func resolveDir(dir string) (string, error) {
	expanded, err := expandHome(dir)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(expanded)
}

// expandHome replaces a leading ~ with the user's home directory.
func expandHome(path string) (string, error) {
	if strings.HasPrefix(path, "~/") || path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, path[1:]), nil
	}
	return path, nil
}

// isSubpath reports whether child is equal to or contained within parent.
func isSubpath(child, parent string) bool {
	// Ensure parent ends with separator for prefix check.
	parentPrefix := parent
	if !strings.HasSuffix(parentPrefix, string(filepath.Separator)) {
		parentPrefix += string(filepath.Separator)
	}
	return child == parent || strings.HasPrefix(child, parentPrefix)
}
