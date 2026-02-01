package claude

import (
	"encoding/json"
	"strings"
)

type ClaudeJson struct {
	Type                 string
	Raw                  json.RawMessage
	System               *ClaudeSystem
	Assistant            *ClaudeAssistant
	User                 *ClaudeUser
	ToolUse              *ClaudeToolUse
	ToolResult           *ClaudeToolResult
	StreamEvent          *ClaudeStreamEventEnvelope
	Result               *ClaudeResult
	ApprovalResponse     *ApprovalResponseLog
	ControlRequest       *ControlRequestMessage
	ControlResponse      *ControlResponseMessage
	ControlCancelRequest *ControlCancelRequestMessage
	Unknown              map[string]json.RawMessage
}

func (c *ClaudeJson) UnmarshalJSON(data []byte) error {
	c.Raw = append([]byte(nil), data...)
	var envelope struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	c.Type = envelope.Type
	switch envelope.Type {
	case "system":
		var payload ClaudeSystem
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.System = &payload
	case "assistant":
		var payload ClaudeAssistant
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.Assistant = &payload
	case "user":
		var payload ClaudeUser
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.User = &payload
	case "tool_use":
		var payload ClaudeToolUse
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.ToolUse = &payload
	case "tool_result":
		var payload ClaudeToolResult
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.ToolResult = &payload
	case "stream_event":
		var payload ClaudeStreamEventEnvelope
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.StreamEvent = &payload
	case "result":
		var payload ClaudeResult
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.Result = &payload
	case "approval_response":
		var payload ApprovalResponseLog
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.ApprovalResponse = &payload
	case "control_request":
		var payload ControlRequestMessage
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.ControlRequest = &payload
	case "control_response":
		var payload ControlResponseMessage
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.ControlResponse = &payload
	case "control_cancel_request":
		var payload ControlCancelRequestMessage
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.ControlCancelRequest = &payload
	default:
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			return err
		}
		c.Unknown = raw
	}
	return nil
}

type ClaudeSystem struct {
	Type          string            `json:"type"`
	Subtype       *string           `json:"subtype,omitempty"`
	SessionID     *string           `json:"session_id,omitempty"`
	Cwd           *string           `json:"cwd,omitempty"`
	Tools         []json.RawMessage `json:"tools,omitempty"`
	Model         *string           `json:"model,omitempty"`
	APIKeySource  *string           `json:"apiKeySource,omitempty"`
	Status        *string           `json:"status,omitempty"`
	SlashCommands []string          `json:"slash_commands,omitempty"`
	Plugins       []ClaudePlugin    `json:"plugins,omitempty"`
}

type ClaudeAssistant struct {
	Type      string        `json:"type"`
	Message   ClaudeMessage `json:"message"`
	SessionID *string       `json:"session_id,omitempty"`
	UUID      *string       `json:"uuid,omitempty"`
}

type ClaudeUser struct {
	Type        string        `json:"type"`
	Message     ClaudeMessage `json:"message"`
	SessionID   *string       `json:"session_id,omitempty"`
	UUID        *string       `json:"uuid,omitempty"`
	IsSynthetic bool          `json:"isSynthetic,omitempty"`
	IsReplay    bool          `json:"isReplay,omitempty"`
}

type ClaudeToolUse struct {
	Type      string         `json:"type"`
	ToolName  string         `json:"tool_name,omitempty"`
	ToolData  ClaudeToolData `json:"-"`
	SessionID *string        `json:"session_id,omitempty"`
}

func (c *ClaudeToolUse) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if v, ok := raw["tool_name"]; ok {
		var name string
		if err := json.Unmarshal(v, &name); err == nil {
			c.ToolName = name
		}
	}
	if v, ok := raw["session_id"]; ok {
		var session string
		if err := json.Unmarshal(v, &session); err == nil {
			c.SessionID = &session
		}
	}
	c.Type = "tool_use"
	_ = json.Unmarshal(data, &c.ToolData)
	return nil
}

type ClaudeToolResult struct {
	Type      string          `json:"type"`
	Result    json.RawMessage `json:"result"`
	IsError   *bool           `json:"is_error,omitempty"`
	SessionID *string         `json:"session_id,omitempty"`
}

type ClaudeStreamEventEnvelope struct {
	Type            string            `json:"type"`
	Event           ClaudeStreamEvent `json:"event"`
	SessionID       *string           `json:"session_id,omitempty"`
	ParentToolUseID *string           `json:"parent_tool_use_id,omitempty"`
	UUID            *string           `json:"uuid,omitempty"`
}

type ClaudeResult struct {
	Type       string                      `json:"type"`
	Subtype    *string                     `json:"subtype,omitempty"`
	IsError    *bool                       `json:"isError,omitempty"`
	DurationMs *uint64                     `json:"durationMs,omitempty"`
	Result     json.RawMessage             `json:"result,omitempty"`
	Error      *string                     `json:"error,omitempty"`
	NumTurns   *uint32                     `json:"numTurns,omitempty"`
	SessionID  *string                     `json:"sessionId,omitempty"`
	ModelUsage map[string]ClaudeModelUsage `json:"modelUsage,omitempty"`
	Usage      *ClaudeUsage                `json:"usage,omitempty"`
}

func (c *ClaudeResult) UnmarshalJSON(data []byte) error {
	type alias ClaudeResult
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	var base alias
	if err := json.Unmarshal(data, &base); err != nil {
		return err
	}
	if base.IsError == nil {
		if value, ok := raw["is_error"]; ok {
			var v bool
			if err := json.Unmarshal(value, &v); err == nil {
				base.IsError = &v
			}
		}
	}
	if base.DurationMs == nil {
		if value, ok := raw["duration_ms"]; ok {
			var v uint64
			if err := json.Unmarshal(value, &v); err == nil {
				base.DurationMs = &v
			}
		}
	}
	if base.NumTurns == nil {
		if value, ok := raw["num_turns"]; ok {
			var v uint32
			if err := json.Unmarshal(value, &v); err == nil {
				base.NumTurns = &v
			}
		}
	}
	if base.SessionID == nil {
		if value, ok := raw["session_id"]; ok {
			var v string
			if err := json.Unmarshal(value, &v); err == nil {
				base.SessionID = &v
			}
		}
	}
	if base.ModelUsage == nil {
		if value, ok := raw["model_usage"]; ok {
			var v map[string]ClaudeModelUsage
			if err := json.Unmarshal(value, &v); err == nil {
				base.ModelUsage = v
			}
		}
	}
	*c = ClaudeResult(base)
	return nil
}

type ClaudeMessage struct {
	ID         *string              `json:"id,omitempty"`
	Type       *string              `json:"type,omitempty"`
	Role       string               `json:"role"`
	Model      *string              `json:"model,omitempty"`
	Content    ClaudeMessageContent `json:"content"`
	StopReason *string              `json:"stop_reason,omitempty"`
}

type ClaudeMessageContent struct {
	Items []ClaudeContentItem
	Text  *string
}

func (c *ClaudeMessageContent) UnmarshalJSON(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	switch data[0] {
	case '[':
		var items []ClaudeContentItem
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		c.Items = items
		return nil
	default:
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		c.Text = &text
		return nil
	}
}

func (c ClaudeMessageContent) ItemsIter() []ClaudeContentItem {
	return c.Items
}

func (c ClaudeMessageContent) AsText() *string {
	return c.Text
}

type ClaudeContentItem struct {
	Type       string
	Text       *string
	Thinking   *string
	ToolUseID  *string
	ToolData   *ClaudeToolData
	ToolResult *ClaudeToolResultItem
	Raw        json.RawMessage
}

type ClaudeToolResultItem struct {
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   *bool           `json:"is_error,omitempty"`
}

func (c *ClaudeContentItem) UnmarshalJSON(data []byte) error {
	c.Raw = append([]byte(nil), data...)
	var envelope struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	c.Type = envelope.Type
	switch envelope.Type {
	case "text":
		var payload struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.Text = &payload.Text
	case "thinking":
		var payload struct {
			Thinking string `json:"thinking"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.Thinking = &payload.Thinking
	case "tool_use":
		var payload struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.ToolUseID = &payload.ID
		var toolData ClaudeToolData
		if err := json.Unmarshal(data, &toolData); err == nil {
			c.ToolData = &toolData
		}
	case "tool_result":
		var payload ClaudeToolResultItem
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.ToolResult = &payload
	}
	return nil
}

func (c ClaudeContentItem) MarshalJSON() ([]byte, error) {
	if len(c.Raw) > 0 {
		return c.Raw, nil
	}
	switch c.Type {
	case "text":
		if c.Text == nil {
			return json.Marshal(map[string]interface{}{"type": "text"})
		}
		return json.Marshal(map[string]interface{}{"type": "text", "text": *c.Text})
	case "thinking":
		if c.Thinking == nil {
			return json.Marshal(map[string]interface{}{"type": "thinking"})
		}
		return json.Marshal(map[string]interface{}{"type": "thinking", "thinking": *c.Thinking})
	case "tool_use":
		payload := map[string]interface{}{"type": "tool_use"}
		if c.ToolUseID != nil {
			payload["id"] = *c.ToolUseID
		}
		if c.ToolData != nil {
			payload["name"] = c.ToolData.GetName()
			payload["input"] = json.RawMessage(c.ToolData.Input)
		}
		return json.Marshal(payload)
	case "tool_result":
		if c.ToolResult != nil {
			return json.Marshal(map[string]interface{}{
				"type":        "tool_result",
				"tool_use_id": c.ToolResult.ToolUseID,
				"content":     json.RawMessage(c.ToolResult.Content),
				"is_error":    c.ToolResult.IsError,
			})
		}
		return json.Marshal(map[string]interface{}{"type": "tool_result"})
	}
	return json.Marshal(map[string]interface{}{"type": c.Type})
}

type ClaudeStreamEvent struct {
	Type         string
	Message      *ClaudeMessage
	ContentIndex *int
	ContentBlock *ClaudeContentItem
	Delta        *ClaudeContentBlockDelta
	MessageDelta *ClaudeMessageDelta
	Usage        *ClaudeUsage
}

func (c *ClaudeStreamEvent) UnmarshalJSON(data []byte) error {
	var envelope struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	c.Type = envelope.Type
	switch envelope.Type {
	case "message_start":
		var payload struct {
			Message ClaudeMessage `json:"message"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.Message = &payload.Message
	case "content_block_start":
		var payload struct {
			Index        int               `json:"index"`
			ContentBlock ClaudeContentItem `json:"content_block"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.ContentIndex = &payload.Index
		c.ContentBlock = &payload.ContentBlock
	case "content_block_delta":
		var payload struct {
			Index int                     `json:"index"`
			Delta ClaudeContentBlockDelta `json:"delta"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.ContentIndex = &payload.Index
		c.Delta = &payload.Delta
	case "content_block_stop":
		var payload struct {
			Index int `json:"index"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.ContentIndex = &payload.Index
	case "message_delta":
		var payload struct {
			Delta *ClaudeMessageDelta `json:"delta"`
			Usage *ClaudeUsage        `json:"usage"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.MessageDelta = payload.Delta
		c.Usage = payload.Usage
	case "message_stop":
		return nil
	default:
		return nil
	}
	return nil
}

type ClaudeContentBlockDelta struct {
	Type     string
	Text     *string
	Thinking *string
}

func (c *ClaudeContentBlockDelta) UnmarshalJSON(data []byte) error {
	var envelope struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	c.Type = envelope.Type
	switch envelope.Type {
	case "text_delta":
		var payload struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.Text = &payload.Text
	case "thinking_delta":
		var payload struct {
			Thinking string `json:"thinking"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return err
		}
		c.Thinking = &payload.Thinking
	}
	return nil
}

type ClaudeMessageDelta struct {
	StopReason   *string `json:"stop_reason,omitempty"`
	StopSequence *string `json:"stop_sequence,omitempty"`
}

type ClaudeUsage struct {
	InputTokens              *uint64 `json:"input_tokens,omitempty"`
	OutputTokens             *uint64 `json:"output_tokens,omitempty"`
	CacheCreationInputTokens *uint64 `json:"cache_creation_input_tokens,omitempty"`
	CacheReadInputTokens     *uint64 `json:"cache_read_input_tokens,omitempty"`
	ServiceTier              *string `json:"service_tier,omitempty"`
}

type ClaudeModelUsage struct {
	ContextWindow *int `json:"context_window,omitempty"`
}

type ClaudeToolData struct {
	Name      string
	Input     json.RawMessage
	TodoWrite *ClaudeTodoWriteInput
	Task      *ClaudeTaskInput
	Glob      *ClaudeGlobInput
	LS        *ClaudeLSInput
	Read      *ClaudeReadInput
	Bash      *ClaudeBashInput
	Grep      *ClaudeGrepInput
	ExitPlan  *ClaudeExitPlanModeInput
	Edit      *ClaudeEditInput
	MultiEdit *ClaudeMultiEditInput
	Write     *ClaudeWriteInput
	Notebook  *ClaudeNotebookEditInput
	WebFetch  *ClaudeWebFetchInput
	WebSearch *ClaudeWebSearchInput
	Oracle    *ClaudeOracleInput
	Mermaid   *ClaudeMermaidInput
	Codebase  *ClaudeCodebaseSearchInput
	UndoEdit  *ClaudeUndoEditInput
	TodoRead  bool
	Unknown   map[string]json.RawMessage
}

func (c *ClaudeToolData) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	name := decodeString(raw, "name", "tool_name")
	input := raw["input"]
	if len(input) == 0 {
		input = raw["tool_input"]
	}
	c.Input = input
	normalized := normalizeToolName(name)
	if normalized == "" {
		normalized = name
	}
	c.Name = normalized

	switch normalized {
	case "TodoWrite":
		c.TodoWrite = parseTodoWriteInput(input)
	case "Task":
		c.Task = parseTaskInput(input)
	case "Glob":
		c.Glob = parseGlobInput(input)
	case "LS":
		c.LS = parseLSInput(input)
	case "Read":
		c.Read = parseReadInput(input)
	case "Bash":
		c.Bash = parseBashInput(input)
	case "Grep":
		c.Grep = parseGrepInput(input)
	case "ExitPlanMode":
		c.ExitPlan = parseExitPlanInput(input)
	case "Edit":
		c.Edit = parseEditInput(input)
	case "MultiEdit":
		c.MultiEdit = parseMultiEditInput(input)
	case "Write":
		c.Write = parseWriteInput(input)
	case "NotebookEdit":
		c.Notebook = parseNotebookEditInput(input)
	case "WebFetch":
		c.WebFetch = parseWebFetchInput(input)
	case "WebSearch":
		c.WebSearch = parseWebSearchInput(input)
	case "Oracle":
		c.Oracle = parseOracleInput(input)
	case "Mermaid":
		c.Mermaid = parseMermaidInput(input)
	case "CodebaseSearchAgent":
		c.Codebase = parseCodebaseSearchInput(input)
	case "UndoEdit":
		c.UndoEdit = parseUndoEditInput(input)
	case "TodoRead":
		c.TodoRead = true
	default:
		c.Unknown = raw
	}
	if c.Unknown == nil && normalized == "" {
		c.Unknown = raw
	}
	return nil
}

func (c ClaudeToolData) GetName() string {
	if c.Name != "" {
		return c.Name
	}
	if c.Unknown != nil {
		if name := decodeString(c.Unknown, "name"); name != "" {
			return name
		}
	}
	return "unknown"
}

type ClaudeTodoItem struct {
	ID       *string `json:"id,omitempty"`
	Content  string  `json:"content"`
	Status   string  `json:"status"`
	Priority *string `json:"priority,omitempty"`
}

type ClaudeEditItem struct {
	OldString *string `json:"old_string,omitempty"`
	NewString *string `json:"new_string,omitempty"`
}

type ClaudeTodoWriteInput struct {
	Todos []ClaudeTodoItem `json:"todos"`
}

type ClaudeTaskInput struct {
	SubagentType *string `json:"subagent_type,omitempty"`
	Description  *string `json:"description,omitempty"`
	Prompt       *string `json:"prompt,omitempty"`
}

type ClaudeGlobInput struct {
	Pattern string  `json:"pattern"`
	Path    *string `json:"path,omitempty"`
	Limit   *int    `json:"limit,omitempty"`
}

type ClaudeLSInput struct {
	Path string `json:"path"`
}

type ClaudeReadInput struct {
	FilePath string `json:"file_path"`
}

type ClaudeBashInput struct {
	Command     string  `json:"command"`
	Description *string `json:"description,omitempty"`
}

type ClaudeGrepInput struct {
	Pattern    string  `json:"pattern"`
	OutputMode *string `json:"output_mode,omitempty"`
	Path       *string `json:"path,omitempty"`
}

type ClaudeExitPlanModeInput struct {
	Plan string `json:"plan"`
}

type ClaudeEditInput struct {
	FilePath  string  `json:"file_path"`
	OldString *string `json:"old_string,omitempty"`
	NewString *string `json:"new_string,omitempty"`
}

type ClaudeMultiEditInput struct {
	FilePath string           `json:"file_path"`
	Edits    []ClaudeEditItem `json:"edits"`
}

type ClaudeWriteInput struct {
	FilePath string `json:"file_path"`
	Content  string `json:"content"`
}

type ClaudeNotebookEditInput struct {
	NotebookPath string  `json:"notebook_path"`
	NewSource    string  `json:"new_source"`
	EditMode     string  `json:"edit_mode"`
	CellID       *string `json:"cell_id,omitempty"`
}

type ClaudeWebFetchInput struct {
	URL    string  `json:"url"`
	Prompt *string `json:"prompt,omitempty"`
}

type ClaudeWebSearchInput struct {
	Query      string `json:"query"`
	NumResults *int   `json:"num_results,omitempty"`
}

type ClaudeOracleInput struct {
	Task    *string  `json:"task,omitempty"`
	Files   []string `json:"files,omitempty"`
	Context *string  `json:"context,omitempty"`
}

type ClaudeMermaidInput struct {
	Code string `json:"code"`
}

type ClaudeCodebaseSearchInput struct {
	Query   *string  `json:"query,omitempty"`
	Path    *string  `json:"path,omitempty"`
	Include []string `json:"include,omitempty"`
	Exclude []string `json:"exclude,omitempty"`
	Limit   *int     `json:"limit,omitempty"`
}

type ClaudeUndoEditInput struct {
	Path  *string `json:"path,omitempty"`
	Steps *int    `json:"steps,omitempty"`
}

type ClaudeToolResultTextItem struct {
	Text string `json:"text"`
}

type ClaudeToolWithInput struct {
	Input json.RawMessage `json:"input"`
}

type AmpBashResult struct {
	Output   string `json:"output"`
	ExitCode int    `json:"exitCode"`
}

func normalizeToolName(name string) string {
	lower := strings.ToLower(name)
	switch lower {
	case "todowrite", "todo_write":
		return "TodoWrite"
	case "task":
		return "Task"
	case "glob":
		return "Glob"
	case "ls", "list_directory":
		return "LS"
	case "read":
		return "Read"
	case "bash":
		return "Bash"
	case "grep":
		return "Grep"
	case "exitplanmode":
		return "ExitPlanMode"
	case "edit", "edit_file":
		return "Edit"
	case "multiedit", "multi_edit":
		return "MultiEdit"
	case "write", "create_file", "write_file":
		return "Write"
	case "notebookedit", "notebook_edit":
		return "NotebookEdit"
	case "webfetch", "read_web_page":
		return "WebFetch"
	case "websearch", "web_search":
		return "WebSearch"
	case "oracle":
		return "Oracle"
	case "mermaid":
		return "Mermaid"
	case "codebasesearchagent", "codebase_search_agent":
		return "CodebaseSearchAgent"
	case "undoedit", "undo_edit":
		return "UndoEdit"
	case "todoread", "todo_read":
		return "TodoRead"
	}
	return name
}

func decodeString(raw map[string]json.RawMessage, keys ...string) string {
	for _, key := range keys {
		if value, ok := raw[key]; ok {
			var s string
			if err := json.Unmarshal(value, &s); err == nil {
				return s
			}
		}
	}
	return ""
}

func decodeOptionalString(raw map[string]json.RawMessage, keys ...string) *string {
	value := decodeString(raw, keys...)
	if value == "" {
		return nil
	}
	return &value
}

func decodeOptionalInt(raw map[string]json.RawMessage, keys ...string) *int {
	for _, key := range keys {
		if value, ok := raw[key]; ok {
			var num int
			if err := json.Unmarshal(value, &num); err == nil {
				return &num
			}
		}
	}
	return nil
}

func decodeStringSlice(raw map[string]json.RawMessage, keys ...string) []string {
	for _, key := range keys {
		if value, ok := raw[key]; ok {
			var items []string
			if err := json.Unmarshal(value, &items); err == nil {
				return items
			}
		}
	}
	return nil
}

func parseTodoWriteInput(input json.RawMessage) *ClaudeTodoWriteInput {
	if len(input) == 0 {
		return &ClaudeTodoWriteInput{}
	}
	var payload struct {
		Todos []ClaudeTodoItem `json:"todos"`
	}
	if err := json.Unmarshal(input, &payload); err != nil {
		return &ClaudeTodoWriteInput{}
	}
	return &ClaudeTodoWriteInput{Todos: payload.Todos}
}

func parseTaskInput(input json.RawMessage) *ClaudeTaskInput {
	if len(input) == 0 {
		return &ClaudeTaskInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeTaskInput{}
	}
	return &ClaudeTaskInput{
		SubagentType: decodeOptionalString(raw, "subagent_type"),
		Description:  decodeOptionalString(raw, "description"),
		Prompt:       decodeOptionalString(raw, "prompt"),
	}
}

func parseGlobInput(input json.RawMessage) *ClaudeGlobInput {
	if len(input) == 0 {
		return &ClaudeGlobInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeGlobInput{}
	}
	pattern := decodeString(raw, "pattern", "filePattern")
	return &ClaudeGlobInput{
		Pattern: pattern,
		Path:    decodeOptionalString(raw, "path"),
		Limit:   decodeOptionalInt(raw, "limit"),
	}
}

func parseLSInput(input json.RawMessage) *ClaudeLSInput {
	if len(input) == 0 {
		return &ClaudeLSInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeLSInput{}
	}
	return &ClaudeLSInput{Path: decodeString(raw, "path")}
}

func parseReadInput(input json.RawMessage) *ClaudeReadInput {
	if len(input) == 0 {
		return &ClaudeReadInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeReadInput{}
	}
	return &ClaudeReadInput{FilePath: decodeString(raw, "file_path", "path")}
}

func parseBashInput(input json.RawMessage) *ClaudeBashInput {
	if len(input) == 0 {
		return &ClaudeBashInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeBashInput{}
	}
	return &ClaudeBashInput{
		Command:     decodeString(raw, "command", "cmd", "command_line"),
		Description: decodeOptionalString(raw, "description"),
	}
}

func parseGrepInput(input json.RawMessage) *ClaudeGrepInput {
	if len(input) == 0 {
		return &ClaudeGrepInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeGrepInput{}
	}
	return &ClaudeGrepInput{
		Pattern:    decodeString(raw, "pattern"),
		OutputMode: decodeOptionalString(raw, "output_mode"),
		Path:       decodeOptionalString(raw, "path"),
	}
}

func parseExitPlanInput(input json.RawMessage) *ClaudeExitPlanModeInput {
	if len(input) == 0 {
		return &ClaudeExitPlanModeInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeExitPlanModeInput{}
	}
	return &ClaudeExitPlanModeInput{Plan: decodeString(raw, "plan")}
}

func parseEditInput(input json.RawMessage) *ClaudeEditInput {
	if len(input) == 0 {
		return &ClaudeEditInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeEditInput{}
	}
	return &ClaudeEditInput{
		FilePath:  decodeString(raw, "file_path", "path"),
		OldString: decodeOptionalString(raw, "old_string", "old_str"),
		NewString: decodeOptionalString(raw, "new_string", "new_str"),
	}
}

func parseMultiEditInput(input json.RawMessage) *ClaudeMultiEditInput {
	if len(input) == 0 {
		return &ClaudeMultiEditInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeMultiEditInput{}
	}
	var edits []ClaudeEditItem
	if value, ok := raw["edits"]; ok {
		_ = json.Unmarshal(value, &edits)
	}
	return &ClaudeMultiEditInput{
		FilePath: decodeString(raw, "file_path", "path"),
		Edits:    edits,
	}
}

func parseWriteInput(input json.RawMessage) *ClaudeWriteInput {
	if len(input) == 0 {
		return &ClaudeWriteInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeWriteInput{}
	}
	return &ClaudeWriteInput{
		FilePath: decodeString(raw, "file_path", "path"),
		Content:  decodeString(raw, "content"),
	}
}

func parseNotebookEditInput(input json.RawMessage) *ClaudeNotebookEditInput {
	if len(input) == 0 {
		return &ClaudeNotebookEditInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeNotebookEditInput{}
	}
	return &ClaudeNotebookEditInput{
		NotebookPath: decodeString(raw, "notebook_path"),
		NewSource:    decodeString(raw, "new_source"),
		EditMode:     decodeString(raw, "edit_mode"),
		CellID:       decodeOptionalString(raw, "cell_id"),
	}
}

func parseWebFetchInput(input json.RawMessage) *ClaudeWebFetchInput {
	if len(input) == 0 {
		return &ClaudeWebFetchInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeWebFetchInput{}
	}
	return &ClaudeWebFetchInput{
		URL:    decodeString(raw, "url"),
		Prompt: decodeOptionalString(raw, "prompt"),
	}
}

func parseWebSearchInput(input json.RawMessage) *ClaudeWebSearchInput {
	if len(input) == 0 {
		return &ClaudeWebSearchInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeWebSearchInput{}
	}
	return &ClaudeWebSearchInput{
		Query:      decodeString(raw, "query"),
		NumResults: decodeOptionalInt(raw, "num_results"),
	}
}

func parseOracleInput(input json.RawMessage) *ClaudeOracleInput {
	if len(input) == 0 {
		return &ClaudeOracleInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeOracleInput{}
	}
	return &ClaudeOracleInput{
		Task:    decodeOptionalString(raw, "task"),
		Files:   decodeStringSlice(raw, "files"),
		Context: decodeOptionalString(raw, "context"),
	}
}

func parseMermaidInput(input json.RawMessage) *ClaudeMermaidInput {
	if len(input) == 0 {
		return &ClaudeMermaidInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeMermaidInput{}
	}
	return &ClaudeMermaidInput{Code: decodeString(raw, "code")}
}

func parseCodebaseSearchInput(input json.RawMessage) *ClaudeCodebaseSearchInput {
	if len(input) == 0 {
		return &ClaudeCodebaseSearchInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeCodebaseSearchInput{}
	}
	return &ClaudeCodebaseSearchInput{
		Query:   decodeOptionalString(raw, "query"),
		Path:    decodeOptionalString(raw, "path"),
		Include: decodeStringSlice(raw, "include"),
		Exclude: decodeStringSlice(raw, "exclude"),
		Limit:   decodeOptionalInt(raw, "limit"),
	}
}

func parseUndoEditInput(input json.RawMessage) *ClaudeUndoEditInput {
	if len(input) == 0 {
		return &ClaudeUndoEditInput{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return &ClaudeUndoEditInput{}
	}
	return &ClaudeUndoEditInput{
		Path:  decodeOptionalString(raw, "path", "file_path"),
		Steps: decodeOptionalInt(raw, "steps"),
	}
}
