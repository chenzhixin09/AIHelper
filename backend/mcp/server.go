package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"

	mcpproto "github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

const defaultServerAddr = "127.0.0.1:18081"

var (
	serverStartOnce sync.Once
	serverStartErr  error
)

// StartServer 启动 MCP Server（全局单例）。
func StartServer(addr string) error {
	if strings.TrimSpace(addr) == "" {
		addr = defaultServerAddr
	}

	serverStartOnce.Do(func() {
		mcpCore := newMCPServer()
		streamServer := mcpserver.NewStreamableHTTPServer(
			mcpCore,
			mcpserver.WithStateLess(true),
			mcpserver.WithEndpointPath("/mcp"),
		)

		mux := http.NewServeMux()
		mux.Handle("/mcp", streamServer)
		httpServer := &http.Server{
			Addr:    addr,
			Handler: mux,
		}

		ln, err := net.Listen("tcp", addr)
		if err != nil {
			serverStartErr = fmt.Errorf("listen mcp server failed: %w", err)
			return
		}

		go func() {
			log.Printf("MCP server started at http://%s/mcp", addr)
			if serveErr := httpServer.Serve(ln); serveErr != nil && serveErr != http.ErrServerClosed {
				log.Printf("MCP server stopped unexpectedly: %v", serveErr)
			}
		}()
	})

	return serverStartErr
}

func newMCPServer() *mcpserver.MCPServer {
	s := mcpserver.NewMCPServer(
		"aihelper-mcp-server",
		"0.1.0",
		mcpserver.WithToolCapabilities(true),
	)

	registerWeatherTool(s)
	return s
}

func registerWeatherTool(s *mcpserver.MCPServer) {
	tool := mcpproto.NewTool(
		"query_weather",
		mcpproto.WithDescription("根据城市名查询天气（当前为演示数据，后续可替换真实天气 API）"),
		mcpproto.WithString("city", mcpproto.Description("城市名称，例如：北京"), mcpproto.Required()),
	)

	s.AddTool(tool, func(ctx context.Context, request mcpproto.CallToolRequest) (*mcpproto.CallToolResult, error) {
		_ = ctx
		city := strings.TrimSpace(mcpproto.ParseString(request, "city", ""))
		if city == "" {
			return mcpproto.NewToolResultError("参数 city 不能为空"), nil
		}

		weather := mockWeatherByCity(city)
		payload := map[string]string{
			"city":        city,
			"weather":     weather,
			"data_source": "mock",
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshal weather result failed: %w", err)
		}
		return mcpproto.NewToolResultText(string(raw)), nil
	})
}

func mockWeatherByCity(city string) string {
	switch city {
	case "北京":
		return "晴，12-22C"
	case "上海":
		return "多云，16-25C"
	case "深圳":
		return "小雨，20-27C"
	default:
		return "未知，15-24C"
	}
}
