package claude

import "encoding/json"

type CLIMessageEnvelope struct {
	Type string `json:"type"`
}

type ControlRequestMessage struct {
	Type      string             `json:"type"`
	RequestID string             `json:"request_id"`
	Request   ControlRequestType `json:"request"`
}

type ControlCancelRequestMessage struct {
	Type      string `json:"type"`
	RequestID string `json:"request_id"`
}

type ControlResponseMessage struct {
	Type     string              `json:"type"`
	Response ControlResponseType `json:"response"`
}

func NewControlResponseMessage(response ControlResponseType) ControlResponseMessage {
	return ControlResponseMessage{
		Type:     "control_response",
		Response: response,
	}
}

type SDKControlRequest struct {
	Type      string                `json:"type"`
	RequestID string                `json:"request_id"`
	Request   SDKControlRequestType `json:"request"`
}

func NewSDKControlRequest(request SDKControlRequestType) SDKControlRequest {
	return SDKControlRequest{
		Type:      "control_request",
		RequestID: newRequestID(),
		Request:   request,
	}
}

type ControlRequestType struct {
	Subtype               string             `json:"subtype"`
	ToolName              string             `json:"tool_name,omitempty"`
	Input                 json.RawMessage    `json:"input,omitempty"`
	PermissionSuggestions []PermissionUpdate `json:"permission_suggestions,omitempty"`
	BlockedPaths          *string            `json:"blocked_paths,omitempty"`
	ToolUseID             *string            `json:"tool_use_id,omitempty"`
	CallbackID            string             `json:"callback_id,omitempty"`
}

type ControlResponseType struct {
	Subtype   string          `json:"subtype"`
	RequestID string          `json:"request_id"`
	Response  json.RawMessage `json:"response,omitempty"`
	Error     *string         `json:"error,omitempty"`
}

type SDKControlRequestType struct {
	Subtype string          `json:"subtype"`
	Mode    PermissionMode  `json:"mode,omitempty"`
	Hooks   json.RawMessage `json:"hooks,omitempty"`
}

type PermissionResult struct {
	Behavior           string             `json:"behavior"`
	UpdatedInput       json.RawMessage    `json:"updatedInput,omitempty"`
	UpdatedPermissions []PermissionUpdate `json:"updatedPermissions,omitempty"`
	Message            string             `json:"message,omitempty"`
	Interrupt          *bool              `json:"interrupt,omitempty"`
}

func NewPermissionAllow(updatedInput json.RawMessage, updates []PermissionUpdate) PermissionResult {
	var updatedPermissions []PermissionUpdate
	if len(updates) > 0 {
		updatedPermissions = updates
	}
	return PermissionResult{
		Behavior:           "allow",
		UpdatedInput:       updatedInput,
		UpdatedPermissions: updatedPermissions,
	}
}

func NewPermissionDeny(message string, interrupt *bool) PermissionResult {
	return PermissionResult{
		Behavior:  "deny",
		Message:   message,
		Interrupt: interrupt,
	}
}

type PermissionUpdateType string

const (
	PermissionUpdateTypeSetMode     PermissionUpdateType = "setMode"
	PermissionUpdateTypeAddRules    PermissionUpdateType = "addRules"
	PermissionUpdateTypeRemoveRules PermissionUpdateType = "removeRules"
	PermissionUpdateTypeClearRules  PermissionUpdateType = "clearRules"
	PermissionUpdateTypeUnknown     PermissionUpdateType = "unknown"
)

type PermissionUpdateDestination string

const (
	PermissionUpdateDestinationSession         PermissionUpdateDestination = "session"
	PermissionUpdateDestinationUserSettings    PermissionUpdateDestination = "userSettings"
	PermissionUpdateDestinationProjectSettings PermissionUpdateDestination = "projectSettings"
	PermissionUpdateDestinationLocalSettings   PermissionUpdateDestination = "localSettings"
	PermissionUpdateDestinationUnknown         PermissionUpdateDestination = "unknown"
)

type PermissionRuleValue struct {
	ToolName    string  `json:"toolName"`
	RuleContent *string `json:"ruleContent,omitempty"`
}

type PermissionUpdate struct {
	UpdateType  PermissionUpdateType         `json:"type"`
	Mode        *PermissionMode              `json:"mode,omitempty"`
	Destination *PermissionUpdateDestination `json:"destination,omitempty"`
	Rules       []PermissionRuleValue        `json:"rules,omitempty"`
	Behavior    *string                      `json:"behavior,omitempty"`
	Directories []string                     `json:"directories,omitempty"`
}

type Message struct {
	Type    string            `json:"type"`
	Message ClaudeUserMessage `json:"message"`
}

type ClaudeUserMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func NewUserMessage(content string) Message {
	return Message{
		Type: "user",
		Message: ClaudeUserMessage{
			Role:    "user",
			Content: content,
		},
	}
}

type PermissionMode string

const (
	PermissionModeDefault           PermissionMode = "default"
	PermissionModeAcceptEdits       PermissionMode = "acceptEdits"
	PermissionModePlan              PermissionMode = "plan"
	PermissionModeBypassPermissions PermissionMode = "bypassPermissions"
)

type ApprovalStatus struct {
	Status string  `json:"status"`
	Reason *string `json:"reason,omitempty"`
}

const (
	ApprovalStatusPending  = "pending"
	ApprovalStatusApproved = "approved"
	ApprovalStatusDenied   = "denied"
	ApprovalStatusTimedOut = "timed_out"
)

type ApprovalResponseLog struct {
	Type           string         `json:"type"`
	CallID         string         `json:"call_id"`
	ToolName       string         `json:"tool_name"`
	ApprovalStatus ApprovalStatus `json:"approval_status"`
}

type ClaudePlugin struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type SlashCommandDescription struct {
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
}
