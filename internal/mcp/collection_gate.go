package mcp

import (
	"context"
	"sync"

	"github.com/mark3labs/mcp-go/mcp"
)

type collectionGate struct {
	mu      sync.Mutex
	running bool
}

type toolHandler func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)

func newCollectionGate() *collectionGate {
	return &collectionGate{}
}

func (g *collectionGate) acquire() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.running {
		return false
	}
	g.running = true
	return true
}

func (g *collectionGate) release() {
	g.mu.Lock()
	g.running = false
	g.mu.Unlock()
}

func withCollectionGate(ctx context.Context, request mcp.CallToolRequest, gate *collectionGate, handler toolHandler) (*mcp.CallToolResult, error) {
	if !gate.acquire() {
		return errResult("another collection is already running; try again after it finishes"), nil
	}
	defer gate.release()
	return handler(ctx, request)
}
