package claude

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

type HistoryStrategy string

const (
	HistoryStrategyDefault   HistoryStrategy = "default"
	HistoryStrategyAmpResume HistoryStrategy = "amp_resume"
)

const defaultClaudeContextWindow = 200000

type ClaudeLogProcessor struct {
	modelName              *string
	mainModelName          *string
	toolMap                map[string]ClaudeToolCallInfo
	strategy               HistoryStrategy
	streamingMessages      map[string]*StreamingMessageState
	streamingMessageID     *string
	lastAssistantMessage   *string
	mainModelContextWindow int
	contextTokensUsed      int
}

type ClaudeToolCallInfo struct {
	EntryIndex int
	ToolName   string
	ToolData   ClaudeToolData
	Content    string
}

func NewClaudeLogProcessor(strategy HistoryStrategy) *ClaudeLogProcessor {
	return &ClaudeLogProcessor{
		toolMap:                make(map[string]ClaudeToolCallInfo),
		strategy:               strategy,
		streamingMessages:      make(map[string]*StreamingMessageState),
		mainModelContextWindow: defaultClaudeContextWindow,
	}
}

func ProcessClaudeLogs(
	msgStore *MsgStore,
	currentDir string,
	entryIndexProvider *EntryIndexProvider,
	strategy HistoryStrategy,
) {
	if msgStore == nil || entryIndexProvider == nil {
		return
	}
	processor := NewClaudeLogProcessor(strategy)
	worktreePath := currentDir
	go func() {
		ch := msgStore.Subscribe(64)
		var buffer strings.Builder
		sessionIDExtracted := false
		var pendingAssistantUUID *string

		flushLine := func(line string) {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				return
			}
			if strings.HasPrefix(trimmed, "Service not running, starting service") ||
				strings.Contains(trimmed, "claude code router service has been successfully stopped") {
				return
			}

			var parsed ClaudeJson
			if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
				if !sessionIDExtracted {
					if sessionID := extractSessionID(&parsed); sessionID != "" {
						msgStore.PushSessionID(sessionID)
						sessionIDExtracted = true
					}
				}

				switch {
				case parsed.User != nil:
					pendingAssistantUUID = nil
					if parsed.User.UUID != nil {
						msgStore.PushMessageID(*parsed.User.UUID)
					}
				case parsed.Assistant != nil:
					pendingAssistantUUID = parsed.Assistant.UUID
				case parsed.Result != nil:
					if pendingAssistantUUID != nil {
						msgStore.PushMessageID(*pendingAssistantUUID)
						pendingAssistantUUID = nil
					}
				}

				patches := processor.normalizeEntries(&parsed, worktreePath, entryIndexProvider)
				for _, patch := range patches {
					msgStore.PushPatch(patch)
				}
			} else {
				entry := NormalizedEntry{
					EntryType: NormalizedEntryType{Type: "system_message"},
					Content:   trimmed,
				}
				patch := ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry)
				msgStore.PushPatch(patch)
			}
		}

		for msg := range ch {
			if msg.Kind != LogMsgStdout {
				continue
			}
			buffer.WriteString(msg.Stdout)
			content := buffer.String()
			if !strings.Contains(content, "\n") {
				continue
			}
			lines := strings.SplitAfter(content, "\n")
			buffer.Reset()
			for i, line := range lines {
				if strings.HasSuffix(line, "\n") {
					flushLine(line)
				} else if i == len(lines)-1 {
					buffer.WriteString(line)
				}
			}
		}

		if buffer.Len() > 0 {
			flushLine(buffer.String())
		}
	}()
}

func extractSessionID(claudeJSON *ClaudeJson) string {
	if claudeJSON == nil {
		return ""
	}
	switch {
	case claudeJSON.Assistant != nil && claudeJSON.Assistant.SessionID != nil:
		return *claudeJSON.Assistant.SessionID
	case claudeJSON.User != nil && claudeJSON.User.SessionID != nil:
		return *claudeJSON.User.SessionID
	case claudeJSON.ToolUse != nil && claudeJSON.ToolUse.SessionID != nil:
		return *claudeJSON.ToolUse.SessionID
	case claudeJSON.ToolResult != nil && claudeJSON.ToolResult.SessionID != nil:
		return *claudeJSON.ToolResult.SessionID
	case claudeJSON.Result != nil && claudeJSON.Result.SessionID != nil:
		return *claudeJSON.Result.SessionID
	}
	return ""
}

func (p *ClaudeLogProcessor) normalizeEntries(
	claudeJSON *ClaudeJson,
	worktreePath string,
	entryIndexProvider *EntryIndexProvider,
) []Patch {
	patches := []Patch{}
	switch {
	case claudeJSON.System != nil:
		system := claudeJSON.System
		if warning := p.warnIfUnmanagedKey(system.APIKeySource); warning != nil {
			patch := ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), *warning)
			patches = append(patches, patch)
		}

		switch {
		case system.Subtype != nil && *system.Subtype == "init":
			if p.mainModelName == nil && system.Model != nil {
				p.mainModelName = system.Model
			}
		case system.Subtype != nil && *system.Subtype == "status":
			if system.Status != nil {
				patches = append(patches, addSystemMessage(*system.Status, entryIndexProvider))
			}
		case system.Subtype != nil && *system.Subtype == "compact_boundary":
		case system.Subtype != nil:
			entry := NormalizedEntry{
				EntryType: NormalizedEntryType{Type: "system_message"},
				Content:   fmt.Sprintf("System: %s", *system.Subtype),
				Metadata:  claudeJSON.Raw,
			}
			patches = append(patches, ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry))
		default:
			entry := NormalizedEntry{
				EntryType: NormalizedEntryType{Type: "system_message"},
				Content:   "System message",
				Metadata:  claudeJSON.Raw,
			}
			patches = append(patches, ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry))
		}
	case claudeJSON.Assistant != nil:
		message := claudeJSON.Assistant.Message
		if patch := extractModelName(p, message, entryIndexProvider); patch != nil {
			patches = append(patches, *patch)
		}

		var streamingMessageState *StreamingMessageState
		if message.ID != nil {
			if state, ok := p.streamingMessages[*message.ID]; ok {
				streamingMessageState = state
				delete(p.streamingMessages, *message.ID)
			}
		}

		for idx, item := range message.Content.ItemsIter() {
			var entryIndex *int
			if streamingMessageState != nil {
				if existing := streamingMessageState.ContentEntryIndex(idx); existing != nil {
					entryIndex = existing
				}
			}

			if item.Type == "tool_use" && item.ToolUseID != nil && item.ToolData != nil {
				toolName := item.ToolData.GetName()
				actionType := extractActionType(*item.ToolData, worktreePath)
				contentText := generateConciseContent(*item.ToolData, actionType, worktreePath)

				metadata := marshalMetadata(item)
				if metadata != nil {
					metadata = setToolCallID(metadata, *item.ToolUseID)
				}

				entry := NormalizedEntry{
					EntryType: NormalizedEntryType{
						Type:       "tool_use",
						ToolName:   &toolName,
						ActionType: actionType,
						Status:     &ToolStatus{Status: "created"},
					},
					Content:  contentText,
					Metadata: metadata,
				}
				isNew := entryIndex == nil
				id := 0
				if isNew {
					id = entryIndexProvider.Next()
				} else {
					id = *entryIndex
				}
				p.toolMap[*item.ToolUseID] = ClaudeToolCallInfo{
					EntryIndex: id,
					ToolName:   toolName,
					ToolData:   *item.ToolData,
					Content:    contentText,
				}
				if isNew {
					patches = append(patches, ConversationPatch{}.AddNormalizedEntry(id, entry))
				} else {
					patches = append(patches, ConversationPatch{}.Replace(id, entry))
				}
			} else if item.Type == "text" || item.Type == "thinking" {
				if entry := contentItemToNormalizedEntry(item, message.Role, worktreePath, &p.lastAssistantMessage); entry != nil {
					isNew := entryIndex == nil
					id := 0
					if isNew {
						id = entryIndexProvider.Next()
					} else {
						id = *entryIndex
					}
					if isNew {
						patches = append(patches, ConversationPatch{}.AddNormalizedEntry(id, *entry))
					} else {
						patches = append(patches, ConversationPatch{}.Replace(id, *entry))
					}
				}
			}
		}
	case claudeJSON.User != nil:
		user := claudeJSON.User
		message := user.Message
		if user.IsReplay {
			return patches
		}

		if p.strategy == HistoryStrategyAmpResume {
			hasText := false
			for _, item := range message.Content.ItemsIter() {
				if item.Type == "text" {
					hasText = true
					break
				}
			}
			if hasText {
				cur := entryIndexProvider.Current()
				if cur > 0 {
					for i := 0; i < cur; i++ {
						patches = append(patches, ConversationPatch{}.RemoveDiff("0"))
					}
					entryIndexProvider.Reset()
					p.toolMap = make(map[string]ClaudeToolCallInfo)
				}
				for _, item := range message.Content.ItemsIter() {
					if item.Type == "text" && item.Text != nil {
						entry := NormalizedEntry{
							EntryType: NormalizedEntryType{Type: "user_message"},
							Content:   *item.Text,
							Metadata:  marshalMetadata(item),
						}
						patches = append(patches, ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry))
					}
				}
			}
		}

		if user.IsSynthetic {
			for _, item := range message.Content.ItemsIter() {
				if item.Type == "text" && item.Text != nil {
					entry := NormalizedEntry{
						EntryType: NormalizedEntryType{Type: "system_message"},
						Content:   *item.Text,
					}
					patches = append(patches, ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry))
				}
			}
		}

		if text := message.Content.AsText(); text != nil {
			content := *text
			if strings.HasPrefix(content, "<local-command-stdout>") && strings.HasSuffix(content, "</local-command-stdout>") {
				content = strings.TrimSuffix(strings.TrimPrefix(content, "<local-command-stdout>"), "</local-command-stdout>")
			}
			patches = append(patches, addSystemMessage(content, entryIndexProvider))
		}

		for _, item := range message.Content.ItemsIter() {
			if item.Type != "tool_result" || item.ToolResult == nil {
				continue
			}
			toolUseID := item.ToolResult.ToolUseID
			info, ok := p.toolMap[toolUseID]
			if !ok {
				continue
			}
			isCommand := info.ToolData.Name == "Bash"
			if isCommand {
				contentStr := rawToString(item.ToolResult.Content)
				result := commandResultFromContent(contentStr, item.ToolResult.IsError)
				status := ToolStatus{Status: "success"}
				if item.ToolResult.IsError != nil && *item.ToolResult.IsError {
					status.Status = "failed"
				}
				actionType := ActionType{Action: "command_run"}
				actionType.Command = &info.Content
				if result != nil {
					actionType.Result = mustMarshalJSON(result)
				}
				entry := NormalizedEntry{
					EntryType: NormalizedEntryType{
						Type:       "tool_use",
						ToolName:   &info.ToolName,
						ActionType: &actionType,
						Status:     &status,
					},
					Content: info.Content,
				}
				patches = append(patches, ConversationPatch{}.Replace(info.EntryIndex, entry))
				continue
			}

			if info.ToolData.Name == "Task" {
				resType, resValue := normalizeClaudeToolResultValue(item.ToolResult.Content)
				status := ToolStatus{Status: "success"}
				if item.ToolResult.IsError != nil && *item.ToolResult.IsError {
					status.Status = "failed"
				}
				var subagentType *string
				if info.ToolData.Task != nil {
					subagentType = info.ToolData.Task.SubagentType
				}
				actionType := ActionType{Action: "task_create"}
				actionType.Description = &info.Content
				actionType.SubagentType = subagentType
				toolResult := ToolResult{Type: resType, Value: resValue}
				actionType.Result = mustMarshalJSON(toolResult)
				entry := NormalizedEntry{
					EntryType: NormalizedEntryType{
						Type:       "tool_use",
						ToolName:   &info.ToolName,
						ActionType: &actionType,
						Status:     &status,
					},
					Content: info.Content,
				}
				patches = append(patches, ConversationPatch{}.Replace(info.EntryIndex, entry))
				continue
			}

			if info.ToolData.Name == "Oracle" || info.ToolData.Name == "Mermaid" ||
				info.ToolData.Name == "CodebaseSearchAgent" || info.ToolData.Name == "NotebookEdit" ||
				info.ToolData.Unknown != nil {
				resType, resValue := normalizeClaudeToolResultValue(item.ToolResult.Content)
				argsToShow := info.ToolData.Input
				label := info.ToolData.GetName()
				if strings.HasPrefix(label, "mcp__") {
					parts := strings.Split(label, "__")
					if len(parts) >= 3 {
						label = fmt.Sprintf("mcp:%s:%s", parts[1], parts[2])
					}
				}
				status := ToolStatus{Status: "success"}
				if item.ToolResult.IsError != nil && *item.ToolResult.IsError {
					status.Status = "failed"
				}
				actionType := ActionType{Action: "tool"}
				actionType.ToolName = &label
				actionType.Arguments = argsToShow
				toolResult := ToolResult{Type: resType, Value: resValue}
				actionType.Result = mustMarshalJSON(toolResult)
				entry := NormalizedEntry{
					EntryType: NormalizedEntryType{
						Type:       "tool_use",
						ToolName:   &label,
						ActionType: &actionType,
						Status:     &status,
					},
					Content: info.Content,
				}
				patches = append(patches, ConversationPatch{}.Replace(info.EntryIndex, entry))
			}
		}
	case claudeJSON.ToolUse != nil:
		toolData := claudeJSON.ToolUse.ToolData
		toolName := toolData.GetName()
		actionType := extractActionType(toolData, worktreePath)
		content := generateConciseContent(toolData, actionType, worktreePath)
		entry := NormalizedEntry{
			EntryType: NormalizedEntryType{
				Type:       "tool_use",
				ToolName:   &toolName,
				ActionType: actionType,
				Status:     &ToolStatus{Status: "created"},
			},
			Content:  content,
			Metadata: claudeJSON.Raw,
		}
		patches = append(patches, ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry))
	case claudeJSON.StreamEvent != nil:
		event := claudeJSON.StreamEvent.Event
		switch event.Type {
		case "message_start":
			if event.Message != nil && event.Message.Role == "assistant" {
				if patch := extractModelName(p, *event.Message, entryIndexProvider); patch != nil {
					patches = append(patches, *patch)
				}
				if event.Message.ID != nil {
					id := *event.Message.ID
					p.streamingMessages[id] = NewStreamingMessageState(event.Message.Role)
					p.streamingMessageID = &id
				} else {
					p.streamingMessageID = nil
				}
			} else {
				p.streamingMessageID = nil
			}
		case "content_block_start":
			if event.ContentIndex != nil && event.ContentBlock != nil {
				if state := p.currentStreamingState(); state != nil {
					state.ContentBlockStart(*event.ContentIndex, *event.ContentBlock)
				}
			}
		case "content_block_delta":
			if event.ContentIndex != nil && event.Delta != nil {
				if state := p.currentStreamingState(); state != nil {
					if patch := state.ApplyContentBlockDelta(
						*event.ContentIndex,
						*event.Delta,
						worktreePath,
						entryIndexProvider,
						&p.lastAssistantMessage,
					); patch != nil {
						patches = append(patches, *patch)
					}
				}
			}
		case "message_delta":
			if claudeJSON.StreamEvent.ParentToolUseID == nil && event.Usage != nil {
				inputTokens := valueOrZero(event.Usage.InputTokens) +
					valueOrZero(event.Usage.CacheCreationInputTokens) +
					valueOrZero(event.Usage.CacheReadInputTokens)
				outputTokens := valueOrZero(event.Usage.OutputTokens)
				totalTokens := int(inputTokens + outputTokens)
				p.contextTokensUsed = totalTokens
				patches = append(patches, p.addTokenUsageEntry(entryIndexProvider))
			}
		case "message_stop":
			if p.streamingMessageID != nil {
				delete(p.streamingMessages, *p.streamingMessageID)
				p.streamingMessageID = nil
			}
		}
	case claudeJSON.Result != nil:
		result := claudeJSON.Result
		if result.ModelUsage != nil && p.mainModelName != nil {
			if usage, ok := result.ModelUsage[*p.mainModelName]; ok && usage.ContextWindow != nil {
				p.mainModelContextWindow = *usage.ContextWindow
				patches = append(patches, p.addTokenUsageEntry(entryIndexProvider))
			}
		}
		if p.strategy == HistoryStrategyAmpResume && result.IsError != nil && *result.IsError {
			errType := NormalizedEntryErrorOther
			entry := NormalizedEntry{
				EntryType: NormalizedEntryType{Type: "error_message", ErrorType: &errType},
				Content:   string(claudeJSON.Raw),
				Metadata:  claudeJSON.Raw,
			}
			patches = append(patches, ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry))
		} else if result.Subtype != nil && *result.Subtype == "success" {
			var text string
			if len(result.Result) > 0 {
				_ = json.Unmarshal(result.Result, &text)
			}
			if text != "" {
				if p.lastAssistantMessage == nil || !strings.Contains(*p.lastAssistantMessage, text) {
					entry := NormalizedEntry{
						EntryType: NormalizedEntryType{Type: "assistant_message"},
						Content:   text,
						Metadata:  claudeJSON.Raw,
					}
					patches = append(patches, ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry))
				}
			}
		}
	case claudeJSON.ApprovalResponse != nil:
		status := claudeJSON.ApprovalResponse.ApprovalStatus
		toolName := claudeJSON.ApprovalResponse.ToolName
		switch status.Status {
		case ApprovalStatusDenied:
			deniedTool := toolName
			content := "User denied this tool use request"
			if status.Reason != nil {
				trimmed := strings.TrimSpace(*status.Reason)
				if trimmed != "" {
					content = trimmed
				}
			}
			entry := NormalizedEntry{
				EntryType: NormalizedEntryType{Type: "user_feedback", DeniedTool: &deniedTool},
				Content:   content,
			}
			patches = append(patches, ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry))
		case ApprovalStatusTimedOut:
			errType := NormalizedEntryErrorOther
			entry := NormalizedEntry{
				EntryType: NormalizedEntryType{Type: "error_message", ErrorType: &errType},
				Content:   fmt.Sprintf("Approval timed out for tool %s", toolName),
			}
			patches = append(patches, ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry))
		}
	case claudeJSON.Unknown != nil:
		entry := NormalizedEntry{
			EntryType: NormalizedEntryType{Type: "system_message"},
			Content:   fmt.Sprintf("Unrecognized JSON message: %s", string(mustMarshalJSON(claudeJSON.Unknown))),
		}
		patches = append(patches, ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry))
	}
	return patches
}

func (p *ClaudeLogProcessor) warnIfUnmanagedKey(apiKeySource *string) *NormalizedEntry {
	if apiKeySource == nil || *apiKeySource != "ANTHROPIC_API_KEY" {
		return nil
	}
	errType := NormalizedEntryErrorOther
	entry := NormalizedEntry{
		EntryType: NormalizedEntryType{Type: "error_message", ErrorType: &errType},
		Content:   "Claude Code + ANTHROPIC_API_KEY detected. Usage will be billed via Anthropic pay-as-you-go instead of your Claude subscription. If this is unintended, please select the `disable_api_key` checkbox in the conding-agent-configurations settings page.",
	}
	return &entry
}

func normalizeClaudeToolResultValue(content json.RawMessage) (ToolResultValueType, json.RawMessage) {
	var contentStr string
	if err := json.Unmarshal(content, &contentStr); err == nil {
		var parsed json.RawMessage
		if err := json.Unmarshal([]byte(contentStr), &parsed); err == nil {
			return ToolResultValueTypeJSON, parsed
		}
		return ToolResultValueTypeMarkdown, mustMarshalJSON(contentStr)
	}

	var items []ClaudeToolResultTextItem
	if err := json.Unmarshal(content, &items); err == nil && len(items) > 0 {
		parts := make([]string, 0, len(items))
		for _, item := range items {
			parts = append(parts, item.Text)
		}
		joined := strings.Join(parts, "\n\n")
		var parsed json.RawMessage
		if err := json.Unmarshal([]byte(joined), &parsed); err == nil {
			return ToolResultValueTypeJSON, parsed
		}
		return ToolResultValueTypeMarkdown, mustMarshalJSON(joined)
	}

	return ToolResultValueTypeJSON, content
}

func contentItemToNormalizedEntry(
	item ClaudeContentItem,
	role string,
	worktreePath string,
	lastAssistantMessage **string,
) *NormalizedEntry {
	switch item.Type {
	case "text":
		if item.Text == nil || role != "assistant" {
			return nil
		}
		*lastAssistantMessage = item.Text
		entry := NormalizedEntry{
			EntryType: NormalizedEntryType{Type: "assistant_message"},
			Content:   *item.Text,
			Metadata:  marshalMetadata(item),
		}
		return &entry
	case "thinking":
		if item.Thinking == nil {
			return nil
		}
		entry := NormalizedEntry{
			EntryType: NormalizedEntryType{Type: "thinking"},
			Content:   *item.Thinking,
			Metadata:  marshalMetadata(item),
		}
		return &entry
	case "tool_use":
		if item.ToolData == nil {
			return nil
		}
		actionType := extractActionType(*item.ToolData, worktreePath)
		content := generateConciseContent(*item.ToolData, actionType, worktreePath)
		toolName := item.ToolData.GetName()
		metadata := marshalMetadata(item)
		if item.ToolUseID != nil && metadata != nil {
			metadata = setToolCallID(metadata, *item.ToolUseID)
		}
		entry := NormalizedEntry{
			EntryType: NormalizedEntryType{
				Type:       "tool_use",
				ToolName:   &toolName,
				ActionType: actionType,
				Status:     &ToolStatus{Status: "created"},
			},
			Content:  content,
			Metadata: metadata,
		}
		return &entry
	}
	return nil
}

func extractActionType(toolData ClaudeToolData, worktreePath string) *ActionType {
	switch toolData.Name {
	case "Read":
		if toolData.Read != nil {
			path := makePathRelative(toolData.Read.FilePath, worktreePath)
			return &ActionType{Action: "file_read", Path: &path}
		}
	case "Edit":
		if toolData.Edit != nil {
			path := makePathRelative(toolData.Edit.FilePath, worktreePath)
			changes := []FileChange{}
			if toolData.Edit.OldString != nil || toolData.Edit.NewString != nil {
				diff := createUnifiedDiff(toolData.Edit.FilePath, valueOrEmpty(toolData.Edit.OldString), valueOrEmpty(toolData.Edit.NewString))
				hasLineNumbers := false
				changes = append(changes, FileChange{Action: "edit", UnifiedDiff: &diff, HasLineNumbers: &hasLineNumbers})
			}
			return &ActionType{Action: "file_edit", Path: &path, Changes: changes}
		}
	case "MultiEdit":
		if toolData.MultiEdit != nil {
			path := makePathRelative(toolData.MultiEdit.FilePath, worktreePath)
			changes := []FileChange{}
			for _, edit := range toolData.MultiEdit.Edits {
				if edit.OldString == nil && edit.NewString == nil {
					continue
				}
				diff := createUnifiedDiff(toolData.MultiEdit.FilePath, valueOrEmpty(edit.OldString), valueOrEmpty(edit.NewString))
				hasLineNumbers := false
				changes = append(changes, FileChange{Action: "edit", UnifiedDiff: &diff, HasLineNumbers: &hasLineNumbers})
			}
			return &ActionType{Action: "file_edit", Path: &path, Changes: changes}
		}
	case "Write":
		if toolData.Write != nil {
			path := makePathRelative(toolData.Write.FilePath, worktreePath)
			content := toolData.Write.Content
			changes := []FileChange{{Action: "write", Content: &content}}
			return &ActionType{Action: "file_edit", Path: &path, Changes: changes}
		}
	case "Bash":
		if toolData.Bash != nil {
			cmd := toolData.Bash.Command
			return &ActionType{Action: "command_run", Command: &cmd}
		}
	case "Grep":
		if toolData.Grep != nil {
			query := toolData.Grep.Pattern
			return &ActionType{Action: "search", Query: &query}
		}
	case "WebFetch":
		if toolData.WebFetch != nil {
			url := toolData.WebFetch.URL
			return &ActionType{Action: "web_fetch", URL: &url}
		}
	case "WebSearch":
		if toolData.WebSearch != nil {
			query := toolData.WebSearch.Query
			return &ActionType{Action: "web_fetch", URL: &query}
		}
	case "Task":
		description := ""
		if toolData.Task != nil {
			if toolData.Task.Description != nil {
				description = *toolData.Task.Description
			} else if toolData.Task.Prompt != nil {
				description = *toolData.Task.Prompt
			}
		}
		action := ActionType{Action: "task_create", Description: &description}
		if toolData.Task != nil {
			action.SubagentType = toolData.Task.SubagentType
		}
		return &action
	case "ExitPlanMode":
		if toolData.ExitPlan != nil {
			plan := toolData.ExitPlan.Plan
			return &ActionType{Action: "plan_presentation", Plan: &plan}
		}
	case "NotebookEdit":
		name := "NotebookEdit"
		return &ActionType{Action: "tool", ToolName: &name, Arguments: toolData.Input}
	case "TodoWrite":
		todos := []TodoItem{}
		if toolData.TodoWrite != nil {
			for _, todo := range toolData.TodoWrite.Todos {
				todos = append(todos, TodoItem{Content: todo.Content, Status: todo.Status, Priority: todo.Priority})
			}
		}
		op := "write"
		return &ActionType{Action: "todo_management", Todos: todos, Operation: &op}
	case "TodoRead":
		op := "read"
		return &ActionType{Action: "todo_management", Operation: &op}
	case "Glob":
		if toolData.Glob != nil {
			query := toolData.Glob.Pattern
			return &ActionType{Action: "search", Query: &query}
		}
	case "LS":
		desc := "List directory"
		return &ActionType{Action: "other", Description: &desc}
	case "Oracle":
		desc := "Oracle"
		return &ActionType{Action: "other", Description: &desc}
	case "Mermaid":
		desc := "Mermaid diagram"
		return &ActionType{Action: "other", Description: &desc}
	case "CodebaseSearchAgent":
		desc := "Codebase search"
		return &ActionType{Action: "other", Description: &desc}
	case "UndoEdit":
		desc := "Undo edit"
		return &ActionType{Action: "other", Description: &desc}
	default:
		name := toolData.GetName()
		if strings.HasPrefix(name, "mcp__") {
			parts := strings.Split(name, "__")
			label := name
			if len(parts) >= 3 {
				label = fmt.Sprintf("mcp:%s:%s", parts[1], parts[2])
			}
			return &ActionType{Action: "tool", ToolName: &label, Arguments: toolData.Input}
		}
		desc := fmt.Sprintf("Tool: %s", name)
		return &ActionType{Action: "other", Description: &desc}
	}
	return nil
}

func generateConciseContent(toolData ClaudeToolData, actionType *ActionType, worktreePath string) string {
	if actionType == nil {
		return toolData.GetName()
	}
	switch actionType.Action {
	case "file_read", "file_edit":
		if actionType.Path != nil {
			return *actionType.Path
		}
	case "command_run":
		if actionType.Command != nil {
			return *actionType.Command
		}
	case "search":
		if actionType.Query != nil {
			return *actionType.Query
		}
	case "web_fetch":
		if actionType.URL != nil {
			return *actionType.URL
		}
	case "task_create":
		if actionType.Description != nil && *actionType.Description != "" {
			return fmt.Sprintf("Task: `%s`", *actionType.Description)
		}
		return "Task"
	case "tool":
		if toolData.Name == "NotebookEdit" && toolData.Notebook != nil {
			return fmt.Sprintf("`%s`", makePathRelative(toolData.Notebook.NotebookPath, worktreePath))
		}
		name := toolData.GetName()
		if strings.HasPrefix(name, "mcp__") {
			parts := strings.Split(name, "__")
			if len(parts) >= 3 {
				return fmt.Sprintf("mcp:%s:%s", parts[1], parts[2])
			}
		}
		return name
	case "plan_presentation":
		if actionType.Plan != nil {
			return *actionType.Plan
		}
	case "todo_management":
		return "TODO list updated"
	case "other":
		switch toolData.Name {
		case "LS":
			if toolData.LS != nil {
				relative := makePathRelative(toolData.LS.Path, worktreePath)
				if relative == "" {
					return "List directory"
				}
				return fmt.Sprintf("List directory: %s", relative)
			}
		case "Glob":
			if toolData.Glob != nil {
				if toolData.Glob.Path != nil {
					return fmt.Sprintf("Find files: `%s` in %s", toolData.Glob.Pattern, makePathRelative(*toolData.Glob.Path, worktreePath))
				}
				return fmt.Sprintf("Find files: `%s`", toolData.Glob.Pattern)
			}
		case "Oracle":
			if toolData.Oracle != nil && toolData.Oracle.Task != nil {
				return fmt.Sprintf("Oracle: `%s`", *toolData.Oracle.Task)
			}
			return "Oracle"
		case "Mermaid":
			return "Mermaid diagram"
		case "CodebaseSearchAgent":
			if toolData.Codebase != nil {
				if toolData.Codebase.Query != nil && toolData.Codebase.Path != nil &&
					*toolData.Codebase.Query != "" && *toolData.Codebase.Path != "" {
					return fmt.Sprintf("Codebase search: `%s` in %s", *toolData.Codebase.Query, makePathRelative(*toolData.Codebase.Path, worktreePath))
				}
				if toolData.Codebase.Query != nil && *toolData.Codebase.Query != "" {
					return fmt.Sprintf("Codebase search: `%s`", *toolData.Codebase.Query)
				}
			}
			return "Codebase search"
		case "UndoEdit":
			if toolData.UndoEdit != nil && toolData.UndoEdit.Path != nil {
				rel := makePathRelative(*toolData.UndoEdit.Path, worktreePath)
				if rel == "" {
					return "Undo edit"
				}
				return fmt.Sprintf("Undo edit: `%s`", rel)
			}
			return "Undo edit"
		}
		return toolData.GetName()
	}
	return toolData.GetName()
}

func (p *ClaudeLogProcessor) addTokenUsageEntry(entryIndexProvider *EntryIndexProvider) Patch {
	totalTokens := p.contextTokensUsed
	contextWindow := p.mainModelContextWindow
	entry := NormalizedEntry{
		EntryType: NormalizedEntryType{
			Type:               "token_usage_info",
			TotalTokens:        &totalTokens,
			ModelContextWindow: &contextWindow,
		},
		Content: fmt.Sprintf("Tokens used: %d / Context window: %d", totalTokens, contextWindow),
	}
	return ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry)
}

func addSystemMessage(content string, entryIndexProvider *EntryIndexProvider) Patch {
	entry := NormalizedEntry{
		EntryType: NormalizedEntryType{Type: "system_message"},
		Content:   content,
	}
	return ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry)
}

func extractModelName(processor *ClaudeLogProcessor, message ClaudeMessage, entryIndexProvider *EntryIndexProvider) *Patch {
	if processor.modelName == nil && message.Model != nil {
		processor.modelName = message.Model
		entry := NormalizedEntry{
			EntryType: NormalizedEntryType{Type: "system_message"},
			Content:   fmt.Sprintf("System initialized with model: %s", *message.Model),
		}
		patch := ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry)
		return &patch
	}
	return nil
}

type StreamingMessageState struct {
	Role     string
	Contents map[int]*StreamingContentState
}

func NewStreamingMessageState(role string) *StreamingMessageState {
	return &StreamingMessageState{Role: role, Contents: make(map[int]*StreamingContentState)}
}

func (s *StreamingMessageState) ContentBlockStart(index int, contentBlock ClaudeContentItem) {
	if state := StreamingContentStateFromContentBlock(contentBlock); state != nil {
		s.Contents[index] = state
	}
}

func (s *StreamingMessageState) ApplyContentBlockDelta(
	index int,
	delta ClaudeContentBlockDelta,
	worktreePath string,
	entryIndexProvider *EntryIndexProvider,
	lastAssistantMessage **string,
) *Patch {
	if _, ok := s.Contents[index]; !ok {
		if state := StreamingContentStateFromDelta(delta); state != nil {
			s.Contents[index] = state
		} else {
			return nil
		}
	}
	entryState := s.Contents[index]
	entryState.ApplyContentDelta(delta)
	contentItem := entryState.ToContentItem()
	entry := contentItemToNormalizedEntry(contentItem, s.Role, worktreePath, lastAssistantMessage)
	if entry == nil {
		return nil
	}
	if entryState.EntryIndex != nil {
		patch := ConversationPatch{}.Replace(*entryState.EntryIndex, *entry)
		return &patch
	}
	entryIndex := entryIndexProvider.Next()
	entryState.EntryIndex = &entryIndex
	patch := ConversationPatch{}.AddNormalizedEntry(entryIndex, *entry)
	return &patch
}

func (s *StreamingMessageState) ContentEntryIndex(index int) *int {
	if entry, ok := s.Contents[index]; ok {
		return entry.EntryIndex
	}
	return nil
}

type StreamingContentKind string

const (
	StreamingContentKindText     StreamingContentKind = "text"
	StreamingContentKindThinking StreamingContentKind = "thinking"
)

type StreamingContentState struct {
	Kind       StreamingContentKind
	Buffer     strings.Builder
	EntryIndex *int
}

func StreamingContentStateFromContentBlock(contentBlock ClaudeContentItem) *StreamingContentState {
	switch contentBlock.Type {
	case "text":
		state := &StreamingContentState{Kind: StreamingContentKindText}
		if contentBlock.Text != nil {
			state.Buffer.WriteString(*contentBlock.Text)
		}
		return state
	case "thinking":
		state := &StreamingContentState{Kind: StreamingContentKindThinking}
		if contentBlock.Thinking != nil {
			state.Buffer.WriteString(*contentBlock.Thinking)
		}
		return state
	}
	return nil
}

func StreamingContentStateFromDelta(delta ClaudeContentBlockDelta) *StreamingContentState {
	switch delta.Type {
	case "text_delta":
		return &StreamingContentState{Kind: StreamingContentKindText}
	case "thinking_delta":
		return &StreamingContentState{Kind: StreamingContentKindThinking}
	}
	return nil
}

func (s *StreamingContentState) ApplyContentDelta(delta ClaudeContentBlockDelta) {
	switch s.Kind {
	case StreamingContentKindText:
		if delta.Text != nil {
			s.Buffer.WriteString(*delta.Text)
		}
	case StreamingContentKindThinking:
		if delta.Thinking != nil {
			s.Buffer.WriteString(*delta.Thinking)
		}
	}
}

func (s *StreamingContentState) ToContentItem() ClaudeContentItem {
	text := s.Buffer.String()
	switch s.Kind {
	case StreamingContentKindText:
		return ClaudeContentItem{Type: "text", Text: &text}
	case StreamingContentKindThinking:
		return ClaudeContentItem{Type: "thinking", Thinking: &text}
	}
	return ClaudeContentItem{}
}

func (p *ClaudeLogProcessor) currentStreamingState() *StreamingMessageState {
	if p.streamingMessageID == nil {
		return nil
	}
	if state, ok := p.streamingMessages[*p.streamingMessageID]; ok {
		return state
	}
	return nil
}

func marshalMetadata(item interface{}) json.RawMessage {
	data, err := json.Marshal(item)
	if err != nil {
		return nil
	}
	return data
}

func setToolCallID(metadata json.RawMessage, toolCallID string) json.RawMessage {
	if len(metadata) == 0 {
		return metadata
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(metadata, &obj); err != nil {
		return metadata
	}
	idRaw, _ := json.Marshal(toolCallID)
	obj["tool_call_id"] = idRaw
	data, err := json.Marshal(obj)
	if err != nil {
		return metadata
	}
	return data
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func valueOrZero(value *uint64) uint64 {
	if value == nil {
		return 0
	}
	return *value
}

func rawToString(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	return string(raw)
}

func commandResultFromContent(content string, isError *bool) *CommandRunResult {
	var parsed AmpBashResult
	if err := json.Unmarshal([]byte(content), &parsed); err == nil {
		code := parsed.ExitCode
		output := parsed.Output
		exitStatus := CommandExitCode(code)
		return &CommandRunResult{
			ExitStatus: &exitStatus,
			Output:     &output,
		}
	}
	output := content
	if isError == nil {
		return &CommandRunResult{
			ExitStatus: nil,
			Output:     &output,
		}
	}
	success := !*isError
	exitStatus := CommandExitSuccess(success)
	return &CommandRunResult{
		ExitStatus: &exitStatus,
		Output:     &output,
	}
}

func mustMarshalJSON(value interface{}) json.RawMessage {
	data, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return data
}
