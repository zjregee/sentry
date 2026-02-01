package claude

import (
	"strconv"
	"strings"
	"sync/atomic"
)

type EntryIndexProvider struct {
	counter atomic.Uint64
}

func NewEntryIndexProvider() *EntryIndexProvider {
	p := &EntryIndexProvider{}
	p.counter.Store(0)
	return p
}

func (p *EntryIndexProvider) Next() int {
	return int(p.counter.Add(1) - 1)
}

func (p *EntryIndexProvider) Current() int {
	return int(p.counter.Load())
}

func (p *EntryIndexProvider) Reset() {
	p.counter.Store(0)
}

func StartEntryIndexProviderFrom(store *MsgStore) *EntryIndexProvider {
	provider := NewEntryIndexProvider()
	maxIndex := -1
	for _, msg := range store.History() {
		if msg.Kind != LogMsgPatch {
			continue
		}
		for _, op := range msg.Patch {
			if op.Op != PatchOperationAdd {
				continue
			}
			if !strings.HasPrefix(op.Path, "/entries/") {
				continue
			}
			idxStr := strings.TrimPrefix(op.Path, "/entries/")
			idx, err := strconv.Atoi(idxStr)
			if err != nil {
				continue
			}
			if idx > maxIndex {
				maxIndex = idx
			}
		}
	}
	if maxIndex >= 0 {
		provider.counter.Store(uint64(maxIndex + 1))
	}
	return provider
}
