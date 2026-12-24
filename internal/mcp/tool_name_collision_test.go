package mcp

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	gabpruntime "github.com/pardeike/gabp-runtime/runtime"
	"github.com/pardeike/gabs/internal/config"
	"github.com/pardeike/gabs/internal/process"
	"github.com/pardeike/gabs/internal/util"
)

// A name remembered from one session must never call a different tool in the
// next one, even when two bridge tools share a strict-safe name and the bridge
// lists them in another order.
func TestRememberedNameNeverCallsPunctuationTwin(t *testing.T) {
	names := []string{"map/get_all", "map/get/all", "map/ping"}
	remembered := map[string]string{}

	first := connectToolNameBridge(t, names)
	for _, name := range names {
		detail := compactDiscoveryCall(t, first, "games_tool_detail", map[string]interface{}{"gameId": "factory", "tool": name})
		remembered[name], _ = detail.StructuredContent["name"].(string)
	}
	if remembered["map/ping"] != "factory_map_ping" {
		t.Fatalf("a tool without a twin was renamed to %q", remembered["map/ping"])
	}

	second := connectToolNameBridge(t, []string{"map/ping", "map/get/all", "map/get_all"})
	for name, exposed := range remembered {
		if called, failed := callToolNameBridge(t, second, exposed); failed || called != name {
			t.Errorf("%q was remembered as %q, which now calls %q (error: %v)", name, exposed, called, failed)
		}
	}

	if called, failed := callToolNameBridge(t, second, "factory_map_get_all"); !failed {
		t.Errorf("the shared name guessed %q instead of failing", called)
	} else if !strings.Contains(called, remembered["map/get_all"]) || !strings.Contains(called, remembered["map/get/all"]) {
		t.Errorf("the error does not offer both tools: %s", called)
	}
}

func callToolNameBridge(t *testing.T, srv *Server, tool string) (string, bool) {
	t.Helper()
	resp := srv.HandleMessage(&Message{JSONRPC: "2.0", ID: 1, Method: "tools/call", Params: map[string]interface{}{
		"name": "games_call_tool", "arguments": map[string]interface{}{"gameId": "factory", "tool": tool},
	}})
	var result ToolResult
	if err := decodeResult(resp.Result, &result); err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		text, _ := json.Marshal(result)
		return string(text), true
	}
	called, _ := result.StructuredContent["called"].(string)
	return called, false
}

// connectToolNameBridge connects a fresh server to a bridge that lists the
// given tools in order and answers each call with the name it received.
func connectToolNameBridge(t *testing.T, names []string) *Server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	tools := make([]map[string]interface{}, len(names))
	for i, name := range names {
		tools[i] = map[string]interface{}{"name": name, "inputSchema": map[string]interface{}{"type": "object"}}
	}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r, w := util.NewLSPFrameReader(conn), util.NewLSPFrameWriter(conn)
		for {
			data, err := r.ReadMessage()
			if err != nil {
				return
			}
			var req util.GABPMessage
			if json.Unmarshal(data, &req) != nil {
				return
			}
			payload := map[string]interface{}{}
			switch req.Method {
			case gabpruntime.MethodSessionHello:
				payload["agentId"] = "example-agent"
				payload["capabilities"] = map[string]interface{}{"methods": []string{gabpruntime.MethodToolsList, gabpruntime.MethodToolsCall}}
			case gabpruntime.MethodToolsList:
				payload["tools"] = tools
			case gabpruntime.MethodToolsCall:
				params, _ := req.Params.(map[string]interface{})
				payload["called"] = params["name"]
			}
			if w.WriteJSON(util.NewGABPResponse(req.ID, payload)) != nil {
				return
			}
		}
	}()

	srv := NewServerForTesting(t, util.NewLogger("error"))
	t.Cleanup(srv.Shutdown)
	cfg := &config.GamesConfig{}
	if err := cfg.AddGame(config.GameConfig{ID: "factory", Name: "Factory", LaunchMode: "DirectPath", Target: "/opt/example/GameName.exe"}); err != nil {
		t.Fatal(err)
	}
	srv.RegisterGameManagementTools(cfg, 10*time.Millisecond, 50*time.Millisecond)

	port := ln.Addr().(*net.TCPAddr).Port
	if err := process.SaveRuntimeState("factory", srv.configDir, process.RuntimeState{
		SchemaVersion: process.RuntimeSchemaVersion,
		GameID:        "factory",
		LaunchID:      "launch-1",
		Generation:    1,
		Phase:         process.PhaseActive,
		Status:        process.RuntimeStateStatusRunning,
		Endpoint:      &process.RuntimeEndpoint{Port: port, Token: "example-token"},
		UpdatedAt:     time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := NewServerGABPConnector(srv, 10*time.Millisecond, 50*time.Millisecond).AttemptConnection(ctx, "factory", port, "example-token"); err != nil {
		t.Fatal(err)
	}
	return srv
}
