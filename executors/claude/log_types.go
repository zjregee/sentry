package claude

import "encoding/json"

type ToolResultValueType string

const (
	ToolResultValueTypeMarkdown ToolResultValueType = "markdown"
	ToolResultValueTypeJSON     ToolResultValueType = "json"
)

type ToolResult struct {
	Type  ToolResultValueType `json:"type"`
	Value json.RawMessage     `json:"value"`
}

func NewMarkdownToolResult(value string) ToolResult {
	encoded, _ := json.Marshal(value)
	return ToolResult{Type: ToolResultValueTypeMarkdown, Value: encoded}
}

func NewJSONToolResult(value json.RawMessage) ToolResult {
	return ToolResult{Type: ToolResultValueTypeJSON, Value: value}
}

type CommandExitStatus struct {
	Type    string `json:"type"`
	Code    *int   `json:"code,omitempty"`
	Success *bool  `json:"success,omitempty"`
}

func CommandExitCode(code int) CommandExitStatus {
	return CommandExitStatus{Type: "exit_code", Code: &code}
}

func CommandExitSuccess(success bool) CommandExitStatus {
	return CommandExitStatus{Type: "success", Success: &success}
}

type CommandRunResult struct {
	ExitStatus *CommandExitStatus `json:"exit_status,omitempty"`
	Output     *string            `json:"output,omitempty"`
}

type NormalizedConversation struct {
	Entries      []NormalizedEntry `json:"entries"`
	SessionID    *string           `json:"session_id,omitempty"`
	ExecutorType string            `json:"executor_type"`
	Prompt       *string           `json:"prompt,omitempty"`
	Summary      *string           `json:"summary,omitempty"`
}

type NormalizedEntryError string

const (
	NormalizedEntryErrorSetupRequired NormalizedEntryError = "setup_required"
	NormalizedEntryErrorOther         NormalizedEntryError = "other"
)

type NormalizedEntryType struct {
	Type               string                `json:"type"`
	DeniedTool         *string               `json:"denied_tool,omitempty"`
	ToolName           *string               `json:"tool_name,omitempty"`
	ActionType         *ActionType           `json:"action_type,omitempty"`
	Status             *ToolStatus           `json:"status,omitempty"`
	ErrorType          *NormalizedEntryError `json:"error_type,omitempty"`
	Failed             *bool                 `json:"failed,omitempty"`
	ExecutionProcesses *int                  `json:"execution_processes,omitempty"`
	NeedsSetup         *bool                 `json:"needs_setup,omitempty"`
	TotalTokens        *int                  `json:"total_tokens,omitempty"`
	ModelContextWindow *int                  `json:"model_context_window,omitempty"`
}

type TokenUsageInfo struct {
	TotalTokens        int `json:"total_tokens"`
	ModelContextWindow int `json:"model_context_window"`
}

type NormalizedEntry struct {
	Timestamp *string             `json:"timestamp,omitempty"`
	EntryType NormalizedEntryType `json:"entry_type"`
	Content   string              `json:"content"`
	Metadata  json.RawMessage     `json:"metadata,omitempty"`
}

type ToolStatus struct {
	Status      string  `json:"status"`
	Reason      *string `json:"reason,omitempty"`
	ApprovalID  *string `json:"approval_id,omitempty"`
	RequestedAt *string `json:"requested_at,omitempty"`
	TimeoutAt   *string `json:"timeout_at,omitempty"`
}

type TodoItem struct {
	Content  string  `json:"content"`
	Status   string  `json:"status"`
	Priority *string `json:"priority,omitempty"`
}

type ActionType struct {
	Action       string          `json:"action"`
	Path         *string         `json:"path,omitempty"`
	Changes      []FileChange    `json:"changes,omitempty"`
	Command      *string         `json:"command,omitempty"`
	Query        *string         `json:"query,omitempty"`
	URL          *string         `json:"url,omitempty"`
	ToolName     *string         `json:"tool_name,omitempty"`
	Arguments    json.RawMessage `json:"arguments,omitempty"`
	Result       json.RawMessage `json:"result,omitempty"`
	Description  *string         `json:"description,omitempty"`
	SubagentType *string         `json:"subagent_type,omitempty"`
	Plan         *string         `json:"plan,omitempty"`
	Todos        []TodoItem      `json:"todos,omitempty"`
	Operation    *string         `json:"operation,omitempty"`
}

type FileChange struct {
	Action         string  `json:"action"`
	Content        *string `json:"content,omitempty"`
	NewPath        *string `json:"new_path,omitempty"`
	UnifiedDiff    *string `json:"unified_diff,omitempty"`
	HasLineNumbers *bool   `json:"has_line_numbers,omitempty"`
}
