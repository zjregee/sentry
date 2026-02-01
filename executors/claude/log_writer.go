package claude

import (
	"context"
	"strings"
)

type MsgStoreLogWriter struct {
	Store *MsgStore
}

func (w MsgStoreLogWriter) LogRaw(_ context.Context, line string) error {
	if w.Store == nil {
		return nil
	}
	if !strings.HasSuffix(line, "\n") {
		line += "\n"
	}
	w.Store.PushStdout(line)
	return nil
}
