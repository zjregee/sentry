package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	ExitPlanModeName       = "ExitPlanMode"
	AutoApproveCallbackID  = "AUTO_APPROVE_CALLBACK_ID"
	StopGitCheckCallbackID = "STOP_GIT_CHECK_CALLBACK_ID"
	toolDenyPrefix         = "The user doesn't want to proceed with this tool use. The tool use was rejected (eg. if it was a file edit, the new_string was NOT written to the file). To tell you how to proceed, the user said: "
)

type LogWriter interface {
	LogRaw(ctx context.Context, line string) error
}

type ApprovalService interface {
	RequestToolApproval(
		ctx context.Context,
		toolName string,
		toolInput json.RawMessage,
		toolUseID string,
	) (ApprovalStatus, error)
}

type RepoContext interface {
	CheckUncommittedChanges(ctx context.Context) (string, error)
}

type ClaudeAgentClient struct {
	logWriter   LogWriter
	approvals   ApprovalService
	autoApprove bool
	repoContext RepoContext
}

func NewClaudeAgentClient(
	logWriter LogWriter,
	approvals ApprovalService,
	repoContext RepoContext,
) *ClaudeAgentClient {
	return &ClaudeAgentClient{
		logWriter:   logWriter,
		approvals:   approvals,
		autoApprove: approvals == nil,
		repoContext: repoContext,
	}
}

func (c *ClaudeAgentClient) LogMessage(ctx context.Context, line string) error {
	if c.logWriter == nil {
		return nil
	}
	return c.logWriter.LogRaw(ctx, line)
}

func (c *ClaudeAgentClient) handleApproval(
	ctx context.Context,
	toolUseID string,
	toolName string,
	toolInput json.RawMessage,
) (PermissionResult, error) {
	if c.approvals == nil {
		return PermissionResult{}, ErrApprovalServiceUnavailable
	}

	status, err := c.approvals.RequestToolApproval(ctx, toolName, toolInput, toolUseID)
	if err != nil {
		return PermissionResult{}, err
	}

	if c.logWriter != nil {
		payload, marshalErr := json.Marshal(ApprovalResponseLog{
			Type:           "approval_response",
			CallID:         toolUseID,
			ToolName:       toolName,
			ApprovalStatus: status,
		})
		if marshalErr != nil {
			return PermissionResult{}, marshalErr
		}
		if err := c.logWriter.LogRaw(ctx, string(payload)); err != nil {
			return PermissionResult{}, err
		}
	}

	switch status.Status {
	case ApprovalStatusApproved:
		if toolName == ExitPlanModeName {
			mode := PermissionModeBypassPermissions
			destination := PermissionUpdateDestinationSession
			return NewPermissionAllow(toolInput, []PermissionUpdate{
				{
					UpdateType:  PermissionUpdateTypeSetMode,
					Mode:        &mode,
					Destination: &destination,
				},
			}), nil
		}
		return NewPermissionAllow(toolInput, nil), nil
	case ApprovalStatusDenied:
		reason := ""
		if status.Reason != nil {
			reason = *status.Reason
		}
		interrupt := false
		return NewPermissionDeny(fmt.Sprintf("%s%s", toolDenyPrefix, reason), &interrupt), nil
	case ApprovalStatusTimedOut:
		interrupt := false
		return NewPermissionDeny("Approval request timed out", &interrupt), nil
	case ApprovalStatusPending:
		interrupt := false
		return NewPermissionDeny("Approval still pending (unexpected)", &interrupt), nil
	default:
		return PermissionResult{}, fmt.Errorf("unknown approval status: %s", status.Status)
	}
}

func (c *ClaudeAgentClient) OnCanUseTool(
	ctx context.Context,
	toolName string,
	input json.RawMessage,
	_ []PermissionUpdate,
	toolUseID *string,
) (PermissionResult, error) {
	if c.autoApprove {
		return NewPermissionAllow(input, nil), nil
	}
	if toolUseID != nil {
		return c.handleApproval(ctx, *toolUseID, toolName, input)
	}
	return NewPermissionAllow(input, nil), nil
}

func (c *ClaudeAgentClient) OnHookCallback(
	ctx context.Context,
	callbackID string,
	input json.RawMessage,
	_ *string,
) (any, error) {
	if callbackID == StopGitCheckCallbackID {
		var payload struct {
			StopHookActive bool `json:"stop_hook_active"`
		}
		if err := json.Unmarshal(input, &payload); err != nil {
			return nil, err
		}
		if payload.StopHookActive {
			return map[string]any{"decision": "approve"}, nil
		}
		if c.repoContext == nil {
			return nil, errors.New("repo context unavailable")
		}
		status, err := c.repoContext.CheckUncommittedChanges(ctx)
		if err != nil {
			return nil, err
		}
		if status == "" {
			return map[string]any{"decision": "approve"}, nil
		}
		return map[string]any{
			"decision": "block",
			"reason": fmt.Sprintf(
				"There are uncommitted changes. Please stage and commit them now with a descriptive commit message.%s",
				status,
			),
		}, nil
	}

	if c.autoApprove {
		return map[string]any{
			"hookSpecificOutput": map[string]any{
				"hookEventName":            "PreToolUse",
				"permissionDecision":       "allow",
				"permissionDecisionReason": "Auto-approved by SDK",
			},
		}, nil
	}

	if callbackID == AutoApproveCallbackID {
		return map[string]any{
			"hookSpecificOutput": map[string]any{
				"hookEventName":            "PreToolUse",
				"permissionDecision":       "allow",
				"permissionDecisionReason": "Approved by SDK",
			},
		}, nil
	}

	return map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":            "PreToolUse",
			"permissionDecision":       "ask",
			"permissionDecisionReason": "Forwarding to canusetool service",
		},
	}, nil
}
