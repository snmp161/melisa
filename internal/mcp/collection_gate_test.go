package mcp

import (
	"context"
	"strings"
	"testing"

	mcpgo "github.com/mark3labs/mcp-go/mcp"
)

func TestCollectionGateReturnsBusyError(t *testing.T) {
	gate := newCollectionGate()
	started := make(chan struct{})
	release := make(chan struct{})
	firstDone := make(chan *mcpgo.CallToolResult, 1)
	handler := func(context.Context, mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
		close(started)
		<-release
		return newTextResult("done"), nil
	}

	go func() {
		result, _ := withCollectionGate(context.Background(), mcpgo.CallToolRequest{}, gate, handler)
		firstDone <- result
	}()
	<-started

	busy, err := withCollectionGate(context.Background(), mcpgo.CallToolRequest{}, gate, newSuccessHandler)
	if err != nil {
		t.Fatalf("second collection: %v", err)
	}
	if !busy.IsError {
		t.Fatal("concurrent collection did not return a busy error")
	}
	content, ok := busy.Content[0].(mcpgo.TextContent)
	if !ok {
		t.Fatalf("unexpected content type: %T", busy.Content[0])
	}
	if !strings.Contains(content.Text, "already running") {
		t.Fatalf("busy error = %q", content.Text)
	}

	close(release)
	if result := <-firstDone; result.IsError {
		t.Fatalf("first collection failed: %+v", result.Content)
	}
	if result, err := withCollectionGate(context.Background(), mcpgo.CallToolRequest{}, gate, newSuccessHandler); err != nil || result.IsError {
		t.Fatalf("collection after release failed: result=%+v err=%v", result, err)
	}
}

func newSuccessHandler(context.Context, mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	return newTextResult("ok"), nil
}
