package llm

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestAdkAgent_Invoke_Manual(t *testing.T) {
	// This hits a real local server — skip it in normal CI runs.
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	factory := &AdkAgentFactory{
		userID:  "u_123",
		appName: "test_agent", // match your agent folder name
		baseURL: "http://localhost:8080/api",
		client:  &http.Client{Timeout: 30 * time.Second},
	}

	ctx := context.Background()

	agent, err := factory.NewSession(ctx, "s_test_1")
	if err != nil {
		t.Fatalf("NewSession failed: %v", err)
	}

	adkAgent, ok := agent.(*AdkAgent)
	if !ok {
		t.Fatalf("expected *AdkAgent, got %T", agent)
	}
	t.Logf("session created: sessionID=%s userID=%s appName=%s",
		adkAgent.sessionID, adkAgent.userID, adkAgent.appName)

	reply, err := agent.Invoke(ctx, "What is the capital of France?")
	if err != nil {
		t.Fatalf("Invoke failed: %v", err)
	}

	t.Logf("reply: %q", reply)

	if reply == "" {
		t.Errorf("expected non-empty reply, got empty string")
	}
}
