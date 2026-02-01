package claude

import (
	"regexp"
	"strings"
	"time"
)

const stderrTimeGap = 2 * time.Second

var ansiEscapeRegexp = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

func NormalizeStderrLogs(msgStore *MsgStore, entryIndexProvider *EntryIndexProvider) {
	if msgStore == nil || entryIndexProvider == nil {
		return
	}
	go func() {
		ch := msgStore.Subscribe(64)
		var buffer strings.Builder
		var lastChunk time.Time

		flush := func() {
			if buffer.Len() == 0 {
				return
			}
			content := stripANSIEscapes(buffer.String())
			buffer.Reset()
			errorType := NormalizedEntryErrorOther
			entry := NormalizedEntry{
				EntryType: NormalizedEntryType{
					Type:      "error_message",
					ErrorType: &errorType,
				},
				Content: content,
			}
			patch := ConversationPatch{}.AddNormalizedEntry(entryIndexProvider.Next(), entry)
			msgStore.PushPatch(patch)
		}

		for msg := range ch {
			if msg.Kind != LogMsgStderr {
				continue
			}
			now := time.Now()
			if !lastChunk.IsZero() && now.Sub(lastChunk) > stderrTimeGap {
				flush()
			}
			buffer.WriteString(msg.Stderr)
			lastChunk = now
		}
		flush()
	}()
}

func stripANSIEscapes(input string) string {
	return ansiEscapeRegexp.ReplaceAllString(input, "")
}
