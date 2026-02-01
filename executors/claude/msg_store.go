package claude

import (
	"encoding/json"
	"sync"
)

type LogMsgKind string

const (
	LogMsgStdout    LogMsgKind = "stdout"
	LogMsgStderr    LogMsgKind = "stderr"
	LogMsgPatch     LogMsgKind = "json_patch"
	LogMsgSessionID LogMsgKind = "session_id"
	LogMsgMessageID LogMsgKind = "message_id"
	LogMsgReady     LogMsgKind = "ready"
	LogMsgFinished  LogMsgKind = "finished"
)

type LogMsg struct {
	Kind      LogMsgKind
	Stdout    string
	Stderr    string
	Patch     Patch
	SessionID string
	MessageID string
}

type MsgStore struct {
	mu      sync.Mutex
	history []storedMsg
	closed  bool
	subs    map[chan LogMsg]struct{}
	bytes   int
}

type storedMsg struct {
	msg   LogMsg
	bytes int
}

const historyBytesLimit = 100000 * 1024

func NewMsgStore() *MsgStore {
	return &MsgStore{subs: make(map[chan LogMsg]struct{})}
}

func (m *MsgStore) Push(msg LogMsg) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	approxBytes := msgApproxBytes(msg)
	for m.bytes+approxBytes > historyBytesLimit && len(m.history) > 0 {
		removed := m.history[0]
		m.history = m.history[1:]
		m.bytes -= removed.bytes
	}
	m.history = append(m.history, storedMsg{msg: msg, bytes: approxBytes})
	m.bytes += approxBytes
	subs := make([]chan LogMsg, 0, len(m.subs))
	for ch := range m.subs {
		subs = append(subs, ch)
	}
	m.mu.Unlock()

	for _, ch := range subs {
		select {
		case ch <- msg:
		default:
		}
	}
}

func (m *MsgStore) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	subs := make([]chan LogMsg, 0, len(m.subs))
	for ch := range m.subs {
		subs = append(subs, ch)
	}
	m.subs = make(map[chan LogMsg]struct{})
	m.mu.Unlock()

	for _, ch := range subs {
		close(ch)
	}
}

func (m *MsgStore) Subscribe(buffer int) <-chan LogMsg {
	return m.HistoryPlusStream(buffer)
}

func (m *MsgStore) History() []LogMsg {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := make([]LogMsg, 0, len(m.history))
	for _, item := range m.history {
		items = append(items, item.msg)
	}
	return items
}

func (m *MsgStore) PushStdout(line string) {
	m.Push(LogMsg{Kind: LogMsgStdout, Stdout: line})
}

func (m *MsgStore) PushStderr(line string) {
	m.Push(LogMsg{Kind: LogMsgStderr, Stderr: line})
}

func (m *MsgStore) PushPatch(patch Patch) {
	m.Push(LogMsg{Kind: LogMsgPatch, Patch: patch})
}

func (m *MsgStore) PushSessionID(sessionID string) {
	m.Push(LogMsg{Kind: LogMsgSessionID, SessionID: sessionID})
}

func (m *MsgStore) PushMessageID(messageID string) {
	m.Push(LogMsg{Kind: LogMsgMessageID, MessageID: messageID})
}

func (m *MsgStore) PushFinished() {
	m.Push(LogMsg{Kind: LogMsgFinished})
}

func (m *MsgStore) HistoryPlusStream(buffer int) <-chan LogMsg {
	output := make(chan LogMsg, buffer)

	m.mu.Lock()
	history := make([]LogMsg, 0, len(m.history))
	for _, item := range m.history {
		history = append(history, item.msg)
	}
	if m.closed {
		m.mu.Unlock()
		go func() {
			for _, msg := range history {
				output <- msg
			}
			close(output)
		}()
		return output
	}
	live := make(chan LogMsg, buffer)
	m.subs[live] = struct{}{}
	m.mu.Unlock()

	go func() {
		for _, msg := range history {
			output <- msg
		}
		for msg := range live {
			output <- msg
		}
		close(output)
	}()

	return output
}

func (m *MsgStore) StdoutChunkedStream(buffer int) <-chan string {
	return m.filterStream(buffer, LogMsgStdout)
}

func (m *MsgStore) StderrChunkedStream(buffer int) <-chan string {
	return m.filterStream(buffer, LogMsgStderr)
}

func (m *MsgStore) filterStream(buffer int, kind LogMsgKind) <-chan string {
	input := m.HistoryPlusStream(buffer)
	output := make(chan string, buffer)
	go func() {
		defer close(output)
		for msg := range input {
			if msg.Kind == LogMsgFinished {
				return
			}
			if msg.Kind != kind {
				continue
			}
			if kind == LogMsgStdout {
				output <- msg.Stdout
			} else {
				output <- msg.Stderr
			}
		}
	}()
	return output
}

func msgApproxBytes(msg LogMsg) int {
	size := 0
	size += len(msg.Stdout)
	size += len(msg.Stderr)
	size += len(msg.SessionID)
	size += len(msg.MessageID)
	if msg.Patch != nil {
		if data, err := json.Marshal(msg.Patch); err == nil {
			size += len(data)
		}
	}
	if size == 0 {
		size = 1
	}
	return size
}
