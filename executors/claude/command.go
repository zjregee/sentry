package claude

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/google/shlex"
)

var (
	ErrInvalidBaseCommand = errors.New("base command cannot be parsed")
	ErrEmptyCommand       = errors.New("base command is empty after parsing")
	ErrInvalidShellParams = errors.New("invalid shell parameters")
)

type CommandParts struct {
	Program string
	Args    []string
}

func (c CommandParts) Resolve() (string, []string, error) {
	resolved, err := exec.LookPath(c.Program)
	if err != nil {
		return "", nil, fmt.Errorf("executable not found: %s", c.Program)
	}
	return resolved, c.Args, nil
}

type CmdOverrides struct {
	BaseCommandOverride *string
	AdditionalParams    []string
	Env                 map[string]string
}

type CommandBuilder struct {
	Base   string
	Params []string
}

func NewCommandBuilder(base string) CommandBuilder {
	return CommandBuilder{Base: base}
}

func (c CommandBuilder) WithParams(params ...string) CommandBuilder {
	c.Params = append([]string{}, params...)
	return c
}

func (c CommandBuilder) ExtendParams(params ...string) CommandBuilder {
	c.Params = append(c.Params, params...)
	return c
}

func (c CommandBuilder) OverrideBase(base string) CommandBuilder {
	c.Base = base
	return c
}

func (c CommandBuilder) BuildInitial() (CommandParts, error) {
	return c.build(nil)
}

func (c CommandBuilder) BuildFollowUp(additionalArgs []string) (CommandParts, error) {
	return c.build(additionalArgs)
}

func (c CommandBuilder) build(additionalArgs []string) (CommandParts, error) {
	parts, err := splitCommandLine(c.Base)
	if err != nil {
		return CommandParts{}, err
	}
	if len(c.Params) > 0 {
		parts = append(parts, c.Params...)
	}
	if len(additionalArgs) > 0 {
		parts = append(parts, additionalArgs...)
	}
	if len(parts) == 0 {
		return CommandParts{}, ErrEmptyCommand
	}
	program := parts[0]
	args := append([]string{}, parts[1:]...)
	return CommandParts{Program: program, Args: args}, nil
}

func splitCommandLine(input string) ([]string, error) {
	parts, err := shlex.Split(input)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidBaseCommand, err)
	}
	if len(parts) == 0 {
		return nil, ErrEmptyCommand
	}
	return parts, nil
}

func applyOverrides(builder CommandBuilder, overrides CmdOverrides) (CommandBuilder, error) {
	if overrides.BaseCommandOverride != nil {
		builder = builder.OverrideBase(*overrides.BaseCommandOverride)
	}
	if len(overrides.AdditionalParams) > 0 {
		var err error
		builder, err = extendShellParams(builder, overrides.AdditionalParams)
		if err != nil {
			return builder, err
		}
	}
	return builder, nil
}

func extendShellParams(builder CommandBuilder, extra []string) (CommandBuilder, error) {
	joined := strings.TrimSpace(strings.Join(extra, " "))
	if joined == "" {
		return builder, nil
	}
	parts, err := shlex.Split(joined)
	if err != nil {
		return builder, fmt.Errorf("%w: %s", ErrInvalidShellParams, err)
	}
	if len(parts) == 0 {
		return builder, nil
	}
	builder = builder.ExtendParams(parts...)
	return builder, nil
}
