package mcp

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	mcpclient "github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	mcpproto "github.com/mark3labs/mcp-go/mcp"
)

const defaultClientBaseURL = "http://127.0.0.1:18081/mcp"

type Client struct {
	baseURL string
	raw     *mcpclient.Client
}

var (
	globalClient     *Client
	globalClientErr  error
	globalClientOnce sync.Once
)

// InitGlobalClient 初始化 MCP Client（全局单例）并完成协议初始化。
func InitGlobalClient(ctx context.Context, baseURL string) (*Client, error) {
	globalClientOnce.Do(func() {
		if strings.TrimSpace(baseURL) == "" {
			baseURL = defaultClientBaseURL
		}
		rawClient, err := mcpclient.NewStreamableHttpClient(
			baseURL,
			transport.WithHTTPTimeout(10*time.Second),
		)
		if err != nil {
			globalClientErr = fmt.Errorf("new streamable mcp client failed: %w", err)
			return
		}
		c := &Client{
			baseURL: baseURL,
			raw:     rawClient,
		}
		if err := c.Initialize(ctx); err != nil {
			globalClientErr = err
			return
		}
		globalClient = c
	})

	return globalClient, globalClientErr
}

func GetGlobalClient() *Client {
	return globalClient
}

// Initialize 启动并初始化官方 MCP Client，再做一次 tools/list 验证连通性。
func (c *Client) Initialize(ctx context.Context) error {
	if c.raw == nil {
		return fmt.Errorf("mcp client is nil")
	}
	if err := c.raw.Start(ctx); err != nil {
		return fmt.Errorf("start mcp transport failed: %w", err)
	}

	_, err := c.raw.Initialize(ctx, mcpproto.InitializeRequest{
		Params: mcpproto.InitializeParams{
			ProtocolVersion: mcpproto.LATEST_PROTOCOL_VERSION,
			Capabilities:    mcpproto.ClientCapabilities{},
			ClientInfo: mcpproto.Implementation{
				Name:    "aihelper-backend-mcp-client",
				Version: "0.1.0",
			},
		},
	})
	if err != nil {
		return fmt.Errorf("initialize failed: %w", err)
	}
	if _, err = c.raw.ListTools(ctx, mcpproto.ListToolsRequest{}); err != nil {
		return fmt.Errorf("tools/list failed: %w", err)
	}
	return nil
}

// CallTool 调用 MCP 工具，返回工具调用结果。
func (c *Client) CallTool(ctx context.Context, toolName string, arguments map[string]any) (*mcpproto.CallToolResult, error) {
	if strings.TrimSpace(toolName) == "" {
		return nil, fmt.Errorf("toolName is empty")
	}
	if arguments == nil {
		arguments = map[string]any{}
	}

	result, err := c.raw.CallTool(ctx, mcpproto.CallToolRequest{
		Params: mcpproto.CallToolParams{
			Name:      toolName,
			Arguments: arguments,
		},
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
