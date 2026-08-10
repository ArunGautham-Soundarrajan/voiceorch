package llm

import "context"

type Agent interface {
	Invoke(ctx context.Context, text string) (string, error)
}

type AgentFactory interface {
	NewSession(ctx context.Context, sessionID string) (Agent, error)
}
