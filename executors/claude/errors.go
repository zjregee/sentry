package claude

import "errors"

var (
	ErrApprovalServiceUnavailable = errors.New("approval service unavailable")
	ErrApprovalCancelled          = errors.New("approval cancelled")
)
