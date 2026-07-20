package cloudnode

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestConnectorAuthenticatesAndEnforcesCapabilityWhitelist(t *testing.T) {
	nodeSecret := nodeSecretPrefix + base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	responses := make(chan []RelayResponse, 1)
	releaseConnection := make(chan struct{})
	var handlerCalls atomic.Int32

	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/node/connect" || r.Header.Get("Authorization") != "Bearer "+nodeSecret {
			http.Error(w, "节点认证失败", http.StatusUnauthorized)
			return
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{relaySubprotocol}})
		if err != nil {
			return
		}
		defer conn.CloseNow()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		requests := []RelayRequest{
			{Version: relayProtocolVersion, Type: "request", RequestID: "11111111-1111-1111-1111-111111111111", Method: http.MethodPost, Path: "/api/project-terminal/run", Body: []byte(`{"command":"pwd"}`)},
			{Version: relayProtocolVersion, Type: "request", RequestID: "22222222-2222-2222-2222-222222222222", Method: http.MethodGet, Path: "/api/mobile/secretary", Body: []byte{}},
		}
		result := make([]RelayResponse, 0, len(requests))
		for _, request := range requests {
			if err := wsjson.Write(ctx, conn, request); err != nil {
				return
			}
			var response RelayResponse
			if err := wsjson.Read(ctx, conn, &response); err != nil {
				return
			}
			result = append(result, response)
		}
		responses <- result
		<-releaseConnection
	}))
	defer remote.Close()

	manager := NewManager(filepath.Join(t.TempDir(), "cloud-node.json"), remote.URL)
	if err := manager.saveCredential(storedCredential{
		Version:    1,
		ServerURL:  remote.URL,
		NodeSecret: nodeSecret,
		Company:    CompanyReference{ID: "company-1", Name: "我的公司"},
		Node:       NodeReference{ID: "node-1", CompanyID: "company-1", Status: "active"},
		CreatedAt:  time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	connector := NewConnector(manager, func(_ context.Context, request RelayRequest) RelayResponse {
		handlerCalls.Add(1)
		return RelayResponse{RequestID: request.RequestID, Status: http.StatusOK, ContentType: "application/json", Body: []byte(`{"ok":true}`)}
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go connector.Run(ctx)

	select {
	case received := <-responses:
		if len(received) != 2 || received[0].Status != http.StatusNotFound || received[1].Status != http.StatusOK {
			t.Fatalf("responses = %#v", received)
		}
		if handlerCalls.Load() != 1 {
			t.Fatalf("handler calls = %d", handlerCalls.Load())
		}
		status, err := manager.CurrentStatus()
		if err != nil || !status.Online {
			t.Fatalf("status = %#v error = %v", status, err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("等待节点中继响应超时")
	}
	close(releaseConnection)
}
