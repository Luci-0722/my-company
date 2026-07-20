package cloudnode

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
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

func TestAllowedRelayCapabilityIncludesOnlyMobileCompanyRoutes(t *testing.T) {
	allowed := []RelayRequest{
		{Method: http.MethodGet, Path: "/api/mobile/directory"},
		{Method: http.MethodPost, Path: "/api/mobile/secretary/transcriptions", Body: []byte(`{"audio":"AA=="}`)},
		{Method: http.MethodGet, Path: "/api/mobile/conversations/conv-1/targets/agent-1"},
		{Method: http.MethodPost, Path: "/api/mobile/conversations/conv-1/targets/group/messages", Body: []byte(`{"content":"你好"}`)},
		{Method: http.MethodGet, Path: "/api/mobile/employees/employee-1/avatar"},
		{Method: http.MethodGet, Path: "/api/mobile/employees/employee-1/configuration"},
		{Method: http.MethodPatch, Path: "/api/mobile/employees/employee-1/configuration", Body: []byte(`{"model_name":"openai/test"}`)},
	}
	for _, request := range allowed {
		if !allowedRelayCapability(request) {
			t.Fatalf("应允许手机公司能力：%s %s", request.Method, request.Path)
		}
	}

	rejected := []RelayRequest{
		{Method: http.MethodPost, Path: "/api/mobile/directory"},
		{Method: http.MethodGet, Path: "/api/mobile/conversations/../targets/agent-1"},
		{Method: http.MethodGet, Path: "/api/mobile/conversations/conv-1/targets/agent%2F1"},
		{Method: http.MethodPost, Path: "/api/mobile/employees/employee-1/avatar"},
		{Method: http.MethodGet, Path: "/api/mobile/employees/employee-1/avatar", Body: []byte("unexpected")},
		{Method: http.MethodDelete, Path: "/api/mobile/employees/employee-1/configuration"},
		{Method: http.MethodGet, Path: "/api/settings/model"},
	}
	for _, request := range rejected {
		if allowedRelayCapability(request) {
			t.Fatalf("不应允许该中继能力：%s %s", request.Method, request.Path)
		}
	}
}

func TestRelayEnvelopeUsesPathSpecificVoiceLimitsAndTimeouts(t *testing.T) {
	voice := RelayRequest{
		Version: relayProtocolVersion, Type: "request", RequestID: "11111111-1111-1111-1111-111111111111",
		Method: http.MethodPost, Path: "/api/mobile/secretary/transcriptions",
	}
	voice.Body = make([]byte, relayMaximumRequestBodyBytes+1)
	if err := validateRelayEnvelope(voice); err != nil {
		t.Fatalf("voice body within dedicated limit should be accepted: %v", err)
	}
	voice.Body = make([]byte, relayMaximumVoiceBodyBytes+1)
	if err := validateRelayEnvelope(voice); !errors.Is(err, errInvalidRelayProtocol) {
		t.Fatalf("oversized voice error = %v", err)
	}

	message := RelayRequest{
		Version: relayProtocolVersion, Type: "request", RequestID: "22222222-2222-2222-2222-222222222222",
		Method: http.MethodPost, Path: "/api/mobile/secretary/messages", Body: make([]byte, relayMaximumRequestBodyBytes+1),
	}
	if err := validateRelayEnvelope(message); !errors.Is(err, errInvalidRelayProtocol) {
		t.Fatalf("oversized normal message error = %v", err)
	}
	if relayTimeout(voice) != relayVoiceRequestTimeout || relayTimeout(message) != relayRequestTimeout {
		t.Fatalf("timeouts = voice %s message %s", relayTimeout(voice), relayTimeout(message))
	}
}
