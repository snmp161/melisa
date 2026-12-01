package mcp

import (
	"context"
	"io"
	"os"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Server wraps the MCP server instance.
type Server struct {
	mcpServer *server.MCPServer
	version   string
}

// NewServer creates a new MCP server with registered tools.
func NewServer(version string) *Server {
	s := server.NewMCPServer("melisa", version, server.WithLogging())
	registerTools(s, newCollectionGate(), version)
	return &Server{mcpServer: s, version: version}
}

// Start runs the server in stdio mode (blocking).
func (s *Server) Start(ctx context.Context) error {
	return s.serveStdio(ctx, os.Stdin, os.Stdout)
}

func (s *Server) serveStdio(ctx context.Context, stdin io.Reader, stdout io.Writer) error {
	stdioServer := server.NewStdioServer(s.mcpServer)
	return stdioServer.Listen(ctx, stdin, stdout)
}

// registerTools adds all supported tools to the server.
func registerTools(s *server.MCPServer, gate *collectionGate, version string) {
	// Tool: get_health
	healthTool := mcp.NewTool("get_health",
		mcp.WithDescription("Tier 1 health snapshot with score, anomalies, load average, and CPU saturation. Uses a 1s sample plus external utility time; some metrics depend on permissions."),
	)
	s.AddTool(healthTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return withCollectionGate(ctx, request, gate, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return handleGetHealth(ctx, request, version)
		})
	})

	// Tool: collect_metrics
	collectTool := mcp.NewTool("collect_metrics",
		mcp.WithDescription("Run a performance profile and return a compact summary with collector errors. Request explicit sections or the full report with detail. Tier 2/3 requires eBPF privileges."),
		mcp.WithString("profile",
			mcp.Description("Analysis depth: quick (10s, basic), standard (30s, all tools), deep (60s, + memleak/stacks)"),
			mcp.DefaultString("quick"),
			mcp.Enum("quick", "standard", "deep"),
		),
		mcp.WithString("focus",
			mcp.Description("Comma-separated subsystems: disk, network, stacks, cpu, memory, process, container, or all"),
		),
		mcp.WithString("duration",
			mcp.Description("Optional positive profile duration override, for example 2s or 1m"),
		),
		mcp.WithNumber("pid",
			mcp.Description("Target positive integer PID for process-specific analysis"),
		),
		mcp.WithString("detail",
			mcp.Description("Response detail level"),
			mcp.DefaultString("summary"),
			mcp.Enum("summary", "errors", "events", "histograms", "stacks", "data", "ai_prompt", "full"),
		),
		mcp.WithNumber("max_events",
			mcp.Description("Maximum events per collector in event/full output (1-10000, default 100)"),
		),
	)
	s.AddTool(collectTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return withCollectionGate(ctx, request, gate, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return handleCollectMetrics(ctx, request, version)
		})
	})

	// Tool: explain_anomaly
	explainTool := mcp.NewTool("explain_anomaly",
		mcp.WithDescription("Get detailed explanation, root causes, and actionable recommendations for a specific anomaly metric. Use list_anomalies to discover available IDs."),
		mcp.WithString("anomaly_id",
			mcp.Required(),
			mcp.Description("Anomaly metric ID (e.g., 'cpu_utilization', 'disk_avg_latency'). Use list_anomalies to see all."),
		),
	)
	s.AddTool(explainTool, handleExplainAnomaly)

	// Tool: list_anomalies
	listTool := mcp.NewTool("list_anomalies",
		mcp.WithDescription("List active and legacy anomaly explanation IDs with brief descriptions. Use with explain_anomaly to get detailed recommendations."),
	)
	s.AddTool(listTool, handleListAnomalies)
}
