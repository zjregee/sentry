package claude

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const slashCommandsDiscoveryTimeout = 120 * time.Second

type SlashCommandDiscoverer struct {
	CLIPath       string
	ExtraArgs     []string
	DisableAPIKey bool
	Timeout       time.Duration
	Cache         *SlashCommandCache
}

type SlashCommandCache struct {
	mu    sync.Mutex
	cache map[string]slashCommandCacheEntry
}

type slashCommandCacheEntry struct {
	commands []SlashCommandDescription
	cachedAt time.Time
}

const (
	slashCommandsCacheTTL      = 5 * time.Minute
	slashCommandsCacheCapacity = 32
)

func NewSlashCommandCache() *SlashCommandCache {
	return &SlashCommandCache{cache: make(map[string]slashCommandCacheEntry)}
}

func (c *SlashCommandCache) Get(key string) ([]SlashCommandDescription, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.cache[key]
	if !ok {
		return nil, false
	}
	if time.Since(entry.cachedAt) > slashCommandsCacheTTL {
		delete(c.cache, key)
		return nil, false
	}
	cloned := make([]SlashCommandDescription, len(entry.commands))
	copy(cloned, entry.commands)
	return cloned, true
}

func (c *SlashCommandCache) Put(key string, value []SlashCommandDescription) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cloned := make([]SlashCommandDescription, len(value))
	copy(cloned, value)
	if len(c.cache) >= slashCommandsCacheCapacity {
		oldestKey := ""
		var oldestTime time.Time
		for entryKey, entry := range c.cache {
			if oldestKey == "" || entry.cachedAt.Before(oldestTime) {
				oldestKey = entryKey
				oldestTime = entry.cachedAt
			}
		}
		if oldestKey != "" {
			delete(c.cache, oldestKey)
		}
	}
	c.cache[key] = slashCommandCacheEntry{commands: cloned, cachedAt: time.Now()}
}

var defaultSlashCommandCache = NewSlashCommandCache()

func (d *SlashCommandDiscoverer) DiscoverAvailableSlashCommands(
	ctx context.Context,
	currentDir string,
) ([]SlashCommandDescription, error) {
	cache := d.Cache
	if cache == nil {
		cache = defaultSlashCommandCache
	}
	cacheKey := slashCommandCacheKey(currentDir, d.CLIPath, d.ExtraArgs, d.DisableAPIKey)
	if cached, ok := cache.Get(cacheKey); ok {
		return cached, nil
	}

	names, plugins, err := d.discoverAvailableCommandAndPlugins(ctx, currentDir)
	if err != nil {
		return nil, err
	}

	descriptions := discoverCustomCommandDescriptions(currentDir, plugins)

	builtin := make(map[string]struct{})
	for _, cmd := range HardcodedSlashCommands() {
		builtin[cmd.Name] = struct{}{}
	}

	seen := make(map[string]struct{})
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
		desc, ok := descriptions[name]
		if ok {
			commands = append(commands, SlashCommandDescription{Name: name, Description: &desc})
		} else {
			commands = append(commands, SlashCommandDescription{Name: name})
		}
	}

	cache.Put(cacheKey, commands)
	return commands, nil
}

func (d *SlashCommandDiscoverer) discoverAvailableCommandAndPlugins(
	ctx context.Context,
	currentDir string,
) ([]string, []ClaudePlugin, error) {
	timeout := d.Timeout
	if timeout == 0 {
		timeout = slashCommandsDiscoveryTimeout
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cliPath := d.CLIPath
	if cliPath == "" {
		cliPath = "claude-code"
	}

	args := []string{"-p", "--verbose", "--output-format=stream-json", "--max-turns", "1"}
	if len(d.ExtraArgs) > 0 {
		args = append(args, d.ExtraArgs...)
	}
	args = append(args, "--", "/")

	cmd := exec.CommandContext(ctx, cliPath, args...)
	cmd.Dir = currentDir
	cmd.Stdin = nil
	cmd.Stderr = io.Discard
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}

	if d.DisableAPIKey {
		env := os.Environ()
		filtered := make([]string, 0, len(env))
		for _, pair := range env {
			if strings.HasPrefix(pair, "ANTHROPIC_API_KEY=") {
				continue
			}
			filtered = append(filtered, pair)
		}
		cmd.Env = filtered
	}

	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}

	names, plugins, err := readSlashCommandsFromStream(stdout)
	_ = cmd.Process.Kill()
	_ = cmd.Wait()

	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return nil, nil, err
		}
		return nil, nil, err
	}

	return names, plugins, nil
}

func readSlashCommandsFromStream(r io.Reader) ([]string, []ClaudePlugin, error) {
	reader := bufio.NewReader(r)
	for {
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, nil, err
		}
		if strings.TrimSpace(line) != "" {
			var payload struct {
				Type          string         `json:"type"`
				Subtype       string         `json:"subtype"`
				SlashCommands []string       `json:"slash_commands"`
				Plugins       []ClaudePlugin `json:"plugins"`
			}
			if err := json.Unmarshal([]byte(line), &payload); err == nil {
				if payload.Type == "system" && payload.Subtype == "init" {
					return payload.SlashCommands, payload.Plugins, nil
				}
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
	}
	return nil, nil, nil
}

func HardcodedSlashCommands() []SlashCommandDescription {
	return []SlashCommandDescription{
		{
			Name:        "compact",
			Description: stringPtr("Clear conversation history but keep a summary in context. Optional: /compact [instructions for summarization]"),
		},
		{
			Name:        "review",
			Description: stringPtr("Review a pull request"),
		},
		{
			Name:        "security-review",
			Description: stringPtr("Complete a security review of the pending changes on the current branch"),
		},
		{
			Name:        "init",
			Description: stringPtr("Initialize a new CLAUDE.md file with codebase documentation"),
		},
		{
			Name:        "pr-comments",
			Description: stringPtr("Get comments from a GitHub pull request"),
		},
		{
			Name:        "context",
			Description: stringPtr("Visualize current context usage as a colored grid"),
		},
		{
			Name:        "cost",
			Description: stringPtr("Show the total cost and duration of the current session"),
		},
		{
			Name:        "release-notes",
			Description: stringPtr("View release notes"),
		},
	}
}

func discoverCustomCommandDescriptions(
	currentDir string,
	plugins []ClaudePlugin,
) map[string]string {
	descriptions := make(map[string]string)

	scan := func(basePath string, prefix string) {
		commandsDir := filepath.Join(basePath, "commands")
		entries, err := os.ReadDir(commandsDir)
		if err == nil {
			for _, entry := range entries {
				if entry.IsDir() {
					continue
				}
				if filepath.Ext(entry.Name()) != ".md" {
					continue
				}
				name := strings.TrimSuffix(entry.Name(), ".md")
				content, err := os.ReadFile(filepath.Join(commandsDir, entry.Name()))
				if err != nil {
					continue
				}
				if desc, ok := extractDescription(string(content)); ok {
					key := name
					if prefix != "" {
						key = prefix + ":" + name
					}
					descriptions[key] = desc
				}
			}
		}

		skillsDir := filepath.Join(basePath, "skills")
		skillEntries, err := os.ReadDir(skillsDir)
		if err == nil {
			for _, entry := range skillEntries {
				if !entry.IsDir() {
					continue
				}
				skillPath := filepath.Join(skillsDir, entry.Name(), "SKILL.md")
				content, err := os.ReadFile(skillPath)
				if err != nil {
					continue
				}
				if desc, ok := extractDescription(string(content)); ok {
					key := entry.Name()
					if prefix != "" {
						key = prefix + ":" + entry.Name()
					}
					descriptions[key] = desc
				}
			}
		}
	}

	scan(filepath.Join(currentDir, ".claude"), "")

	if homeDir, err := os.UserHomeDir(); err == nil {
		scan(filepath.Join(homeDir, ".claude"), "")
	}

	for _, plugin := range plugins {
		scan(plugin.Path, plugin.Name)
		scan(filepath.Join(plugin.Path, ".claude"), plugin.Name)
	}

	return descriptions
}

func extractDescription(content string) (string, bool) {
	if !strings.HasPrefix(content, "---") {
		return "", false
	}
	rest := content[3:]
	end := strings.Index(rest, "---")
	if end == -1 {
		return "", false
	}
	frontmatter := rest[:end]
	for _, line := range strings.Split(frontmatter, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "description:") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "description:")), true
		}
	}
	return "", false
}

func stringPtr(value string) *string {
	return &value
}

func slashCommandCacheKey(currentDir string, cliPath string, extraArgs []string, disableAPIKey bool) string {
	path := cliPath
	if path == "" {
		path = "claude-code"
	}
	args := strings.Join(extraArgs, " ")
	return strings.Join([]string{currentDir, path, args, fmt.Sprintf("disable_api_key=%t", disableAPIKey)}, "::")
}
