package llm

import "context"

type Agent interface {
	// Invoke returns the complete reply.
	Invoke(ctx context.Context, text string) (string, error)
	// InvokeSSE calls onText with each piece of the reply as it arrives.
	InvokeSSE(ctx context.Context, text string, modelResp chan string) error
}
