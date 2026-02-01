package claude

import (
	"path/filepath"
	"strings"
)

func makePathRelative(path string, worktree string) string {
	if path == "" {
		return ""
	}
	if worktree == "" {
		return filepath.ToSlash(path)
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	absWorktree, err := filepath.Abs(worktree)
	if err != nil {
		return filepath.ToSlash(path)
	}
	rel, err := filepath.Rel(absWorktree, absPath)
	if err != nil {
		return filepath.ToSlash(path)
	}
	rel = filepath.ToSlash(rel)
	if rel == "." {
		return ""
	}
	if strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(path)
	}
	return rel
}
