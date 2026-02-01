package claude

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

type PatchOperation string

const (
	PatchOperationAdd     PatchOperation = "add"
	PatchOperationReplace PatchOperation = "replace"
	PatchOperationRemove  PatchOperation = "remove"
)

type PatchType struct {
	Type    string      `json:"type"`
	Content interface{} `json:"content"`
}

const (
	PatchTypeNormalizedEntry = "NORMALIZED_ENTRY"
	PatchTypeStdout          = "STDOUT"
	PatchTypeStderr          = "STDERR"
	PatchTypeDiff            = "DIFF"
)

type PatchEntry struct {
	Op    PatchOperation `json:"op"`
	Path  string         `json:"path"`
	Value interface{}    `json:"value,omitempty"`
}

type Patch []PatchEntry

func EscapeJSONPointerSegment(s string) string {
	s = strings.ReplaceAll(s, "~", "~0")
	return strings.ReplaceAll(s, "/", "~1")
}

type ConversationPatch struct{}

func (ConversationPatch) AddNormalizedEntry(entryIndex int, entry NormalizedEntry) Patch {
	return Patch{
		{
			Op:   PatchOperationAdd,
			Path: fmt.Sprintf("/entries/%d", entryIndex),
			Value: PatchType{
				Type:    PatchTypeNormalizedEntry,
				Content: entry,
			},
		},
	}
}

func (ConversationPatch) AddStdout(entryIndex int, entry string) Patch {
	return Patch{
		{
			Op:   PatchOperationAdd,
			Path: fmt.Sprintf("/entries/%d", entryIndex),
			Value: PatchType{
				Type:    PatchTypeStdout,
				Content: entry,
			},
		},
	}
}

func (ConversationPatch) AddStderr(entryIndex int, entry string) Patch {
	return Patch{
		{
			Op:   PatchOperationAdd,
			Path: fmt.Sprintf("/entries/%d", entryIndex),
			Value: PatchType{
				Type:    PatchTypeStderr,
				Content: entry,
			},
		},
	}
}

func (ConversationPatch) AddDiff(entryIndex string, diff json.RawMessage) Patch {
	return Patch{
		{
			Op:   PatchOperationAdd,
			Path: fmt.Sprintf("/entries/%s", entryIndex),
			Value: PatchType{
				Type:    PatchTypeDiff,
				Content: diff,
			},
		},
	}
}

func (ConversationPatch) ReplaceDiff(entryIndex string, diff json.RawMessage) Patch {
	return Patch{
		{
			Op:   PatchOperationReplace,
			Path: fmt.Sprintf("/entries/%s", entryIndex),
			Value: PatchType{
				Type:    PatchTypeDiff,
				Content: diff,
			},
		},
	}
}

func (ConversationPatch) RemoveDiff(entryIndex string) Patch {
	return Patch{
		{
			Op:   PatchOperationRemove,
			Path: fmt.Sprintf("/entries/%s", entryIndex),
		},
	}
}

func (ConversationPatch) Replace(entryIndex int, entry NormalizedEntry) Patch {
	return Patch{
		{
			Op:   PatchOperationReplace,
			Path: fmt.Sprintf("/entries/%d", entryIndex),
			Value: PatchType{
				Type:    PatchTypeNormalizedEntry,
				Content: entry,
			},
		},
	}
}

func (ConversationPatch) Remove(entryIndex int) Patch {
	return Patch{
		{
			Op:   PatchOperationRemove,
			Path: fmt.Sprintf("/entries/%d", entryIndex),
		},
	}
}

func ExtractNormalizedEntryFromPatch(patch Patch) (int, *NormalizedEntry, bool) {
	for i := len(patch) - 1; i >= 0; i-- {
		op := patch[i]
		path := op.Path
		if !strings.HasPrefix(path, "/entries/") {
			continue
		}
		idxStr := strings.TrimPrefix(path, "/entries/")
		idx, err := strconv.Atoi(idxStr)
		if err != nil {
			continue
		}
		entry, ok := normalizedEntryFromValue(op.Value)
		if !ok {
			continue
		}
		return idx, entry, true
	}
	return 0, nil, false
}

func normalizedEntryFromValue(value interface{}) (*NormalizedEntry, bool) {
	switch typed := value.(type) {
	case PatchType:
		if typed.Type != PatchTypeNormalizedEntry {
			return nil, false
		}
		if entry, ok := typed.Content.(NormalizedEntry); ok {
			return &entry, true
		}
		data, err := json.Marshal(typed.Content)
		if err != nil {
			return nil, false
		}
		var entry NormalizedEntry
		if err := json.Unmarshal(data, &entry); err != nil {
			return nil, false
		}
		return &entry, true
	case map[string]interface{}:
		if t, ok := typed["type"].(string); !ok || t != PatchTypeNormalizedEntry {
			return nil, false
		}
		content, ok := typed["content"]
		if !ok {
			return nil, false
		}
		data, err := json.Marshal(content)
		if err != nil {
			return nil, false
		}
		var entry NormalizedEntry
		if err := json.Unmarshal(data, &entry); err != nil {
			return nil, false
		}
		return &entry, true
	default:
		data, err := json.Marshal(value)
		if err != nil {
			return nil, false
		}
		var wrapper struct {
			Type    string          `json:"type"`
			Content json.RawMessage `json:"content"`
		}
		if err := json.Unmarshal(data, &wrapper); err != nil {
			return nil, false
		}
		if wrapper.Type != PatchTypeNormalizedEntry {
			return nil, false
		}
		var entry NormalizedEntry
		if err := json.Unmarshal(wrapper.Content, &entry); err != nil {
			return nil, false
		}
		return &entry, true
	}
}

func SlashCommandsPatch(commands []SlashCommandDescription, discovering bool, errMsg *string) Patch {
	return Patch{
		{
			Op:    PatchOperationReplace,
			Path:  "/commands",
			Value: commands,
		},
		{
			Op:    PatchOperationReplace,
			Path:  "/discovering",
			Value: discovering,
		},
		{
			Op:    PatchOperationReplace,
			Path:  "/error",
			Value: errMsg,
		},
	}
}
