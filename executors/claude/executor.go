package claude

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type AppendPrompt struct {
	Value *string
}

func (a AppendPrompt) CombinePrompt(prompt string) string {
	if a.Value == nil {
		return prompt
	}
	return prompt + *a.Value
}

type ClaudeCode struct {
	AppendPrompt               AppendPrompt
	ClaudeCodeRouter           *bool
	Plan                       *bool
	Approvals                  *bool
	Model                      *string
	DangerouslySkipPermissions *bool
	DisableAPIKey              *bool
	Cmd                        CmdOverrides
	ApprovalsService           ApprovalService
}

type SpawnedProcess struct {
	Cmd      *exec.Cmd
	Cancel   context.CancelFunc
	Done     <-chan error
	MsgStore *MsgStore
}

func baseCommand(useRouter bool) string {
	if useRouter {
		return "npx -y @musistudio/claude-code-router@1.0.66 code"
	}
	return "npx -y @anthropic-ai/claude-code@2.1.22"
}

func (c *ClaudeCode) PermissionMode() PermissionMode {
	if c.Plan != nil && *c.Plan {
		return PermissionModePlan
	}
	if c.Approvals != nil && *c.Approvals {
		return PermissionModeDefault
	}
	return PermissionModeBypassPermissions
}

func (c *ClaudeCode) GetHooks(commitReminder bool) json.RawMessage {
	hooks := map[string]interface{}{}
	if commitReminder {
		hooks["Stop"] = []map[string]interface{}{
			{
				"hookCallbackIds": []string{StopGitCheckCallbackID},
			},
		}
	}

	plan := c.Plan != nil && *c.Plan
	approvals := c.Approvals != nil && *c.Approvals
	if plan {
		hooks["PreToolUse"] = []map[string]interface{}{
			{
				"matcher":         "^ExitPlanMode$",
				"hookCallbackIds": []string{"tool_approval"},
			},
			{
				"matcher":         "^(?!ExitPlanMode$).*",
				"hookCallbackIds": []string{AutoApproveCallbackID},
			},
		}
	} else if approvals {
		hooks["PreToolUse"] = []map[string]interface{}{
			{
				"matcher":         "^(?!(Glob|Grep|NotebookRead|Read|Task|TodoWrite)$).*",
				"hookCallbackIds": []string{"tool_approval"},
			},
		}
	}

	data, err := json.Marshal(hooks)
	if err != nil {
		return nil
	}
	return data
}

func (c *ClaudeCode) buildCommandBuilder() (CommandBuilder, error) {
	useRouter := c.ClaudeCodeRouter != nil && *c.ClaudeCodeRouter
	builder := NewCommandBuilder(baseCommand(useRouter)).WithParams("-p")

	plan := c.Plan != nil && *c.Plan
	approvals := c.Approvals != nil && *c.Approvals
	if plan || approvals {
		builder = builder.ExtendParams("--permission-prompt-tool=stdio")
		builder = builder.ExtendParams(fmt.Sprintf("--permission-mode=%s", PermissionModeBypassPermissions))
	}
	if c.DangerouslySkipPermissions != nil && *c.DangerouslySkipPermissions {
		builder = builder.ExtendParams("--dangerously-skip-permissions")
	}
	if c.Model != nil {
		builder = builder.ExtendParams("--model", *c.Model)
	}
	builder = builder.ExtendParams(
		"--verbose",
		"--output-format=stream-json",
		"--input-format=stream-json",
		"--include-partial-messages",
		"--replay-user-messages",
		"--disallowedTools=AskUserQuestion",
	)

	return applyOverrides(builder, c.Cmd)
}

func (c *ClaudeCode) Spawn(
	ctx context.Context,
	currentDir string,
	prompt string,
	env ExecutionEnv,
) (*SpawnedProcess, error) {
	builder, err := c.buildCommandBuilder()
	if err != nil {
		return nil, err
	}
	parts, err := builder.BuildInitial()
	if err != nil {
		return nil, err
	}
	return c.spawnInternal(ctx, currentDir, prompt, parts, env)
}

func (c *ClaudeCode) SpawnFollowUp(
	ctx context.Context,
	currentDir string,
	prompt string,
	sessionID string,
	resetToMessageID *string,
	env ExecutionEnv,
) (*SpawnedProcess, error) {
	builder, err := c.buildCommandBuilder()
	if err != nil {
		return nil, err
	}
	args := []string{"--resume", sessionID}
	if resetToMessageID != nil {
		args = append(args, "--resume-session-at", *resetToMessageID)
	}
	parts, err := builder.BuildFollowUp(args)
	if err != nil {
		return nil, err
	}
	return c.spawnInternal(ctx, currentDir, prompt, parts, env)
}

func (c *ClaudeCode) spawnInternal(
	ctx context.Context,
	currentDir string,
	prompt string,
	commandParts CommandParts,
	env ExecutionEnv,
) (*SpawnedProcess, error) {
	program, args, err := commandParts.Resolve()
	if err != nil {
		return nil, err
	}
	combinedPrompt := c.AppendPrompt.CombinePrompt(prompt)

	cmd := exec.Command(program, args...)
	setProcessGroup(cmd)
	cmd.Dir = currentDir

	runtimeEnv := env.WithProfile(c.Cmd)
	if runtimeEnv.Vars == nil {
		runtimeEnv.Vars = map[string]string{}
	}
	runtimeEnv.Vars["NPM_CONFIG_LOGLEVEL"] = "error"
	removeKeys := []string{}
	if c.DisableAPIKey != nil && *c.DisableAPIKey {
		removeKeys = append(removeKeys, "ANTHROPIC_API_KEY")
	}
	runtimeEnv.ApplyToCommand(cmd, removeKeys...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	msgStore := NewMsgStore()
	entryIndexProvider := StartEntryIndexProviderFrom(msgStore)
	ProcessClaudeLogs(msgStore, currentDir, entryIndexProvider, HistoryStrategyDefault)
	NormalizeStderrLogs(msgStore, entryIndexProvider)

	cancelCtx, cancel := context.WithCancel(ctx)

	logWriter := MsgStoreLogWriter{Store: msgStore}
	client := NewClaudeAgentClient(logWriter, c.ApprovalsService, runtimeEnv.RepoContext)
	protocolPeer := SpawnProtocolPeer(stdin, stdout, client, cancelCtx)

	hooks := c.GetHooks(env.CommitReminder)
	if err := protocolPeer.Initialize(hooks); err != nil {
		msgStore.PushStdout(fmt.Sprintf("Error: Failed to initialize - %v\n", err))
	}
	if err := protocolPeer.SetPermissionMode(c.PermissionMode()); err != nil {
		msgStore.PushStdout(fmt.Sprintf("Warning: Failed to set permission mode - %v\n", err))
	}
	if err := protocolPeer.SendUserMessage(combinedPrompt); err != nil {
		msgStore.PushStdout(fmt.Sprintf("Error: Failed to send prompt - %v\n", err))
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
		msgStore.PushFinished()
		msgStore.Close()
	}()

	go func() {
		<-cancelCtx.Done()
		_ = protocolPeer.Interrupt()
		terminateProcess(cmd, done, 10*time.Second)
	}()

	go streamLines(stderr, func(line string) {
		msgStore.PushStderr(line)
	})

	_ = protocolPeer

	return &SpawnedProcess{
		Cmd:      cmd,
		Cancel:   cancel,
		Done:     done,
		MsgStore: msgStore,
	}, nil
}

func streamLines(reader io.Reader, onLine func(string)) {
	buf := bufio.NewReader(reader)
	for {
		line, err := buf.ReadString('\n')
		if line != "" {
			onLine(line)
		}
		if err != nil {
			return
		}
	}
}

type AvailabilityInfo struct {
	Type              string `json:"type"`
	LastAuthTimestamp *int64 `json:"last_auth_timestamp,omitempty"`
}

func (a AvailabilityInfo) IsAvailable() bool {
	return a.Type == "LOGIN_DETECTED" || a.Type == "INSTALLATION_FOUND"
}

func (c *ClaudeCode) AvailabilityInfo() AvailabilityInfo {
	home, err := os.UserHomeDir()
	if err != nil {
		return AvailabilityInfo{Type: "NOT_FOUND"}
	}
	authPath := filepath.Join(home, ".claude.json")
	info, err := os.Stat(authPath)
	if err != nil {
		return AvailabilityInfo{Type: "NOT_FOUND"}
	}
	ts := info.ModTime().Unix()
	return AvailabilityInfo{Type: "LOGIN_DETECTED", LastAuthTimestamp: &ts}
}

func (c *ClaudeCode) DefaultMCPConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude.json")
}

func (c *ClaudeCode) AvailableSlashCommands(
	ctx context.Context,
	currentDir string,
) <-chan Patch {
	ch := make(chan Patch, 2)
	defaults := HardcodedSlashCommands()
	ch <- SlashCommandsPatch(defaults, true, nil)

	go func() {
		defer close(ch)
		commands, err := c.discoverAvailableSlashCommands(ctx, currentDir)
		if err != nil {
			errMsg := err.Error()
			ch <- SlashCommandsPatch(defaults, false, &errMsg)
			return
		}
		merged := reorderSlashCommands(append(commands, defaults...))
		ch <- SlashCommandsPatch(merged, false, nil)
	}()

	return ch
}

func (c *ClaudeCode) discoverAvailableSlashCommands(ctx context.Context, currentDir string) ([]SlashCommandDescription, error) {
	builder, err := c.buildSlashCommandsDiscoveryCommandBuilder()
	if err != nil {
		return nil, err
	}
	parts, err := builder.BuildInitial()
	if err != nil {
		return nil, err
	}
	program, args, err := parts.Resolve()
	if err != nil {
		return nil, err
	}
	commandKey := strings.Join(append([]string{program}, args...), " ")
	cacheKey := fmt.Sprintf("%s::%s", currentDir, commandKey)
	if cached, ok := defaultSlashCommandCache.Get(cacheKey); ok {
		return cached, nil
	}

	timeout := 120 * time.Second
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = currentDir
	cmd.Stdin = nil
	cmd.Stderr = io.Discard

	runtimeEnv := ExecutionEnv{}.WithProfile(c.Cmd)
	removeKeys := []string{}
	if c.DisableAPIKey != nil && *c.DisableAPIKey {
		removeKeys = append(removeKeys, "ANTHROPIC_API_KEY")
	}
	runtimeEnv.ApplyToCommand(cmd, removeKeys...)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	names, plugins, err := readSlashCommandsFromStream(stdout)
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if err != nil {
		return nil, err
	}

	descriptions := discoverCustomCommandDescriptions(currentDir, plugins)
	builtin := map[string]struct{}{}
	for _, cmd := range HardcodedSlashCommands() {
		builtin[cmd.Name] = struct{}{}
	}

	seen := map[string]struct{}{}
	filtered := make([]string, 0, len(names))
	for _, name := range names {
		if name == "" {
			continue
		}
		if _, ok := builtin[name]; ok {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		filtered = append(filtered, name)
	}

	commands := make([]SlashCommandDescription, 0, len(filtered))
	for _, name := range filtered {
		if desc, ok := descriptions[name]; ok {
			commands = append(commands, SlashCommandDescription{Name: name, Description: &desc})
		} else {
			commands = append(commands, SlashCommandDescription{Name: name})
		}
	}
	defaultSlashCommandCache.Put(cacheKey, commands)
	return commands, nil
}

func (c *ClaudeCode) buildSlashCommandsDiscoveryCommandBuilder() (CommandBuilder, error) {
	useRouter := c.ClaudeCodeRouter != nil && *c.ClaudeCodeRouter
	builder := NewCommandBuilder(baseCommand(useRouter)).WithParams("-p")
	builder = builder.ExtendParams(
		"--verbose",
		"--output-format=stream-json",
		"--max-turns",
		"1",
		"--",
		"/",
	)
	return applyOverrides(builder, c.Cmd)
}

func reorderSlashCommands(commands []SlashCommandDescription) []SlashCommandDescription {
	var compact *SlashCommandDescription
	var review *SlashCommandDescription
	remaining := []SlashCommandDescription{}
	for _, cmd := range commands {
		switch cmd.Name {
		case "compact":
			copy := cmd
			compact = &copy
		case "review":
			copy := cmd
			review = &copy
		default:
			remaining = append(remaining, cmd)
		}
	}
	ordered := []SlashCommandDescription{}
	if compact != nil {
		ordered = append(ordered, *compact)
	}
	if review != nil {
		ordered = append(ordered, *review)
	}
	ordered = append(ordered, remaining...)
	return ordered
}
