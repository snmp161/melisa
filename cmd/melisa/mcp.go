package main

import (
	"context"
	"os/signal"
	"syscall"

	"github.com/snmp161/melisa/internal/mcp"
	"github.com/spf13/cobra"
)

func newMCPCmd(start func(context.Context) error) *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Start Model Context Protocol (MCP) server",
		Long: `Starts a JSON-RPC server implementing the Model Context Protocol (MCP).
This allows AI agents (e.g., Claude Desktop, Cursor) to interactively
control melisa to diagnose system issues.

Communication happens over standard input/output (stdio).`,
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			if start != nil {
				return start(ctx)
			}

			srv := mcp.NewServer(version)
			return srv.Start(ctx)
		},
	}
}
