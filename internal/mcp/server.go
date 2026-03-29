package mcp

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"whatsapp-mcp-go/internal/whatsapp"
)

type MCPServer struct {
	server *server.MCPServer
	client *whatsapp.Client
}

func NewMCPServer(client *whatsapp.Client) *MCPServer {
	s := server.NewMCPServer(
		"WhatsApp MCP",
		"1.0.0",
		server.WithToolCapabilities(true),
	)

	mcpServer := &MCPServer{
		server: s,
		client: client,
	}

	// Register tools
	s.AddTool(mcp.NewTool("list_chats",
		mcp.WithDescription("List recent WhatsApp chats/contacts"),
		mcp.WithNumber("limit", mcp.Description("Maximum number of chats to return (default 20)")),
	), mcpServer.handleListChats)

	s.AddTool(mcp.NewTool("get_messages",
		mcp.WithDescription("Get messages from a WhatsApp chat"),
		mcp.WithString("jid", mcp.Required(), mcp.Description("WhatsApp JID (e.g., 49123456789@s.whatsapp.net)")),
		mcp.WithNumber("limit", mcp.Description("Maximum messages to return (default 50)")),
	), mcpServer.handleGetMessages)

	s.AddTool(mcp.NewTool("search_messages",
		mcp.WithDescription("Search across WhatsApp messages"),
		mcp.WithString("query", mcp.Required(), mcp.Description("Search query")),
		mcp.WithNumber("limit", mcp.Description("Maximum results (default 20)")),
	), mcpServer.handleSearchMessages)

	s.AddTool(mcp.NewTool("get_contact",
		mcp.WithDescription("Get contact info for a WhatsApp user"),
		mcp.WithString("jid", mcp.Required(), mcp.Description("WhatsApp JID (e.g., 49123456789@s.whatsapp.net)")),
	), mcpServer.handleGetContact)

	return mcpServer
}

func (s *MCPServer) handleListChats(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	limit := 20
	if l, ok := args["limit"].(float64); ok {
		limit = int(l)
	}

	result, err := s.client.ListChats(ctx, limit)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(result), nil
}

func (s *MCPServer) handleGetMessages(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	jid, ok := args["jid"].(string)
	if !ok {
		return mcp.NewToolResultError("jid is required"), nil
	}

	limit := 50
	if l, ok := args["limit"].(float64); ok {
		limit = int(l)
	}

	result, err := s.client.GetMessages(ctx, jid, limit)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(result), nil
}

func (s *MCPServer) handleSearchMessages(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	query, ok := args["query"].(string)
	if !ok {
		return mcp.NewToolResultError("query is required"), nil
	}

	limit := 20
	if l, ok := args["limit"].(float64); ok {
		limit = int(l)
	}

	result, err := s.client.SearchMessages(ctx, query, limit)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(result), nil
}

func (s *MCPServer) handleGetContact(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	jid, ok := args["jid"].(string)
	if !ok {
		return mcp.NewToolResultError("jid is required"), nil
	}

	result, err := s.client.GetContact(ctx, jid)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(result), nil
}

func (s *MCPServer) ServeStdio() error {
	return server.ServeStdio(s.server)
}
