package claude

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type ExecutionEnv struct {
	Vars           map[string]string
	RepoContext    RepoContext
	CommitReminder bool
}

func NewExecutionEnv(repoContext RepoContext, commitReminder bool) ExecutionEnv {
	return ExecutionEnv{
		Vars:           map[string]string{},
		RepoContext:    repoContext,
		CommitReminder: commitReminder,
	}
}

func (e ExecutionEnv) WithProfile(cmd CmdOverrides) ExecutionEnv {
	if len(cmd.Env) == 0 {
		return e
	}
	merged := make(map[string]string, len(e.Vars)+len(cmd.Env))
	for k, v := range e.Vars {
		merged[k] = v
	}
	for k, v := range cmd.Env {
		merged[k] = v
	}
	e.Vars = merged
	return e
}

func (e ExecutionEnv) ApplyToCommand(cmd *exec.Cmd, removeKeys ...string) {
	env := os.Environ()
	if len(e.Vars) > 0 || len(removeKeys) > 0 {
		env = mergeEnv(env, e.Vars, removeKeys)
		cmd.Env = env
	}
}

func mergeEnv(base []string, overrides map[string]string, removeKeys []string) []string {
	removed := make(map[string]struct{}, len(removeKeys))
	for _, key := range removeKeys {
		removed[key] = struct{}{}
	}

	envMap := make(map[string]string, len(base))
	for _, pair := range base {
		if pair == "" {
			continue
		}
		idx := strings.Index(pair, "=")
		if idx < 0 {
			continue
		}
		key := pair[:idx]
		if _, ok := removed[key]; ok {
			continue
		}
		envMap[key] = pair[idx+1:]
	}

	for key, value := range overrides {
		if _, ok := removed[key]; ok {
			continue
		}
		envMap[key] = value
	}

	result := make([]string, 0, len(envMap))
	for key, value := range envMap {
		result = append(result, fmt.Sprintf("%s=%s", key, value))
	}
	return result
}

type WorkspaceRepoContext struct {
	WorkspaceRoot string
	RepoNames     []string
}

func (w WorkspaceRepoContext) RepoPaths() []string {
	if len(w.RepoNames) == 0 {
		if w.WorkspaceRoot == "" {
			return nil
		}
		return []string{w.WorkspaceRoot}
	}
	paths := make([]string, 0, len(w.RepoNames))
	for _, name := range w.RepoNames {
		paths = append(paths, filepath.Join(w.WorkspaceRoot, name))
	}
	return paths
}

func (w WorkspaceRepoContext) CheckUncommittedChanges(ctx context.Context) (string, error) {
	repoPaths := w.RepoPaths()
	if len(repoPaths) == 0 {
		return "", nil
	}

	var allStatus strings.Builder
	for _, repoPath := range repoPaths {
		if _, err := os.Stat(filepath.Join(repoPath, ".git")); err != nil {
			continue
		}
		cmd := exec.CommandContext(ctx, "git", "status", "--porcelain")
		cmd.Dir = repoPath
		output, err := cmd.Output()
		if err != nil {
			continue
		}
		if len(output) == 0 {
			continue
		}
		var statusOutput strings.Builder
		scanner := bufio.NewScanner(strings.NewReader(string(output)))
		for scanner.Scan() {
			statusOutput.WriteString(scanner.Text())
			statusOutput.WriteString("\n")
		}
		allStatus.WriteString("\n")
		allStatus.WriteString(repoPath)
		allStatus.WriteString(":\n")
		allStatus.WriteString(statusOutput.String())
	}

	return allStatus.String(), nil
}
