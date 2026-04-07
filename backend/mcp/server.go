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
	weatherClient := NewWeatherAPIClient()
	tool := mcpproto.NewTool(
		"query_weather",
		mcpproto.WithDescription("根据城市名查询实时天气信息"),
		mcpproto.WithString("city", mcpproto.Description("城市名称，例如：北京"), mcpproto.Required()),
	)

	s.AddTool(tool, func(ctx context.Context, request mcpproto.CallToolRequest) (*mcpproto.CallToolResult, error) {
		city := strings.TrimSpace(mcpproto.ParseString(request, "city", ""))
		if city == "" {
			return mcpproto.NewToolResultError("参数 city 不能为空"), nil
		}

		weather, err := weatherClient.GetWeather(ctx, city)
		if err != nil {
			return mcpproto.NewToolResultError(fmt.Sprintf("查询天气失败: %v", err)), nil
		}
		payload := map[string]any{
			"city":             city,
			"location":         weather.Location,
			"weather":          weather.Condition,
			"temperature_c":    weather.Temperature,
			"humidity_percent": weather.Humidity,
			"wind_kmph":        weather.WindSpeed,
			"data_source":      "wttr.in",
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshal weather result failed: %w", err)
		}
		return mcpproto.NewToolResultText(string(raw)), nil
	})
}
