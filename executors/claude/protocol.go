package claude

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
)

type ProtocolPeer struct {
	stdin  io.Writer
	mu     sync.Mutex
	errCh  chan error
	doneCh chan struct{}
}

func SpawnProtocolPeer(
	stdin io.Writer,
	stdout io.Reader,
	client *ClaudeAgentClient,
	ctx context.Context,
) *ProtocolPeer {
	peer := &ProtocolPeer{
		stdin:  stdin,
		errCh:  make(chan error, 1),
		doneCh: make(chan struct{}),
	}
	go peer.readLoop(stdout, client, ctx)
	return peer
}

func (p *ProtocolPeer) Errors() <-chan error {
	return p.errCh
}

func (p *ProtocolPeer) Done() <-chan struct{} {
	return p.doneCh
}

func (p *ProtocolPeer) readLoop(stdout io.Reader, client *ClaudeAgentClient, ctx context.Context) {
	defer close(p.doneCh)

	var interruptOnce sync.Once
	go func() {
		<-ctx.Done()
		interruptOnce.Do(func() {
			_ = p.Interrupt()
		})
	}()

	reader := bufio.NewReader(stdout)
	for {
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			p.reportError(err)
			return
		}

		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			if logErr := client.LogMessage(ctx, trimmed); logErr != nil {
				p.reportError(logErr)
				return
			}

			msgType, typeErr := cliMessageType(trimmed)
			if typeErr == nil {
				switch msgType {
				case "control_request":
					var requestMsg ControlRequestMessage
					if err := json.Unmarshal([]byte(trimmed), &requestMsg); err == nil {
						p.handleControlRequest(ctx, client, requestMsg.RequestID, requestMsg.Request)
					}
				case "result":
					return
				}
			}
		}

		if errors.Is(err, io.EOF) {
			return
		}
	}
}

func (p *ProtocolPeer) handleControlRequest(
	ctx context.Context,
	client *ClaudeAgentClient,
	requestID string,
	request ControlRequestType,
) {
	switch request.Subtype {
	case "can_use_tool":
		result, err := client.OnCanUseTool(
			ctx,
			request.ToolName,
			request.Input,
			request.PermissionSuggestions,
			request.ToolUseID,
		)
		if err != nil {
			if errors.Is(err, ErrApprovalCancelled) {
				return
			}
			_ = p.SendError(requestID, err.Error())
			return
		}
		_ = p.SendHookResponse(requestID, result)
	case "hook_callback":
		hookOutput, err := client.OnHookCallback(ctx, request.CallbackID, request.Input, request.ToolUseID)
		if err != nil {
			_ = p.SendError(requestID, err.Error())
			return
		}
		_ = p.SendHookResponse(requestID, hookOutput)
	}
}

func (p *ProtocolPeer) SendHookResponse(requestID string, hookOutput any) error {
	payload, err := json.Marshal(hookOutput)
	if err != nil {
		return err
	}
	return p.sendJSON(NewControlResponseMessage(ControlResponseType{
		Subtype:   "success",
		RequestID: requestID,
		Response:  payload,
	}))
}

func (p *ProtocolPeer) SendError(requestID string, errMsg string) error {
	return p.sendJSON(NewControlResponseMessage(ControlResponseType{
		Subtype:   "error",
		RequestID: requestID,
		Error:     &errMsg,
	}))
}

func (p *ProtocolPeer) sendJSON(message any) error {
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.stdin.Write(payload); err != nil {
		return err
	}
	if _, err := p.stdin.Write([]byte("\n")); err != nil {
		return err
	}
	if flusher, ok := p.stdin.(interface{ Flush() error }); ok {
		if err := flusher.Flush(); err != nil {
			return err
		}
	}
	return nil
}

func (p *ProtocolPeer) SendUserMessage(content string) error {
	return p.sendJSON(NewUserMessage(content))
}

func (p *ProtocolPeer) Initialize(hooks json.RawMessage) error {
	return p.sendJSON(NewSDKControlRequest(SDKControlRequestType{
		Subtype: "initialize",
		Hooks:   hooks,
	}))
}

func (p *ProtocolPeer) Interrupt() error {
	return p.sendJSON(NewSDKControlRequest(SDKControlRequestType{
		Subtype: "interrupt",
	}))
}

func (p *ProtocolPeer) SetPermissionMode(mode PermissionMode) error {
	return p.sendJSON(NewSDKControlRequest(SDKControlRequestType{
		Subtype: "set_permission_mode",
		Mode:    mode,
	}))
}

func (p *ProtocolPeer) reportError(err error) {
	select {
	case p.errCh <- err:
	default:
	}
}

func cliMessageType(line string) (string, error) {
	var envelope CLIMessageEnvelope
	if err := json.Unmarshal([]byte(line), &envelope); err != nil {
		return "", err
	}
	return envelope.Type, nil
}
