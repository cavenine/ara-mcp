// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ara

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestDo_TimeoutLeavesMutationUnknown(t *testing.T) {
	var requests atomic.Int64
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		<-release
	}))
	defer server.Close()
	defer close(release)

	client, err := New(Config{BaseURL: server.URL, Timeout: 20 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}

	result, err := client.do(t.Context(), request{
		Method:     http.MethodPost,
		Route:      "/sequences/{id}/start",
		PathParams: map[string]string{"id": "7db1118d-57d9-4657-9779-8e1e619b12c4"},
	}, nil)
	if err == nil {
		t.Fatal("Do() error = nil, want timeout")
	}
	if result.Outcome != OutcomeUnknown {
		t.Fatalf("Do() outcome = %q, want %q", result.Outcome, OutcomeUnknown)
	}
	if result.RetrySafe {
		t.Fatal("start timeout marked retry-safe without Ara idempotency support")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Do() error = %v, want context deadline exceeded", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("upstream requests = %d, want 1", got)
	}
}

func TestNew_RejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name   string
		config Config
	}{
		{name: "relative base url", config: Config{BaseURL: "/api/v1"}},
		{name: "url credentials", config: Config{BaseURL: "http://user:password@example.test"}},
		{name: "unsupported scheme", config: Config{BaseURL: "ftp://example.test"}},
		{name: "negative timeout", config: Config{BaseURL: "http://example.test", Timeout: -time.Second}},
		{name: "oversized response limit", config: Config{BaseURL: "http://example.test", MaxResponseBytes: defaultMaxResponseBytes + 1}},
		{name: "too many read retries", config: Config{BaseURL: "http://example.test", ReadRetries: maxReadRetries + 1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := New(test.config); err == nil {
				t.Fatal("New() error = nil, want invalid configuration error")
			}
		})
	}
}

func TestDo_RejectsInvalidRouteBeforeDispatch(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests.Add(1)
	}))
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.do(t.Context(), request{
		Method:     http.MethodGet,
		Route:      "/sequences/{id}",
		PathParams: map[string]string{"id": "one/two"},
	}, nil)
	if err == nil {
		t.Fatal("Do() error = nil for a path parameter containing a slash")
	}
	if got := requests.Load(); got != 0 {
		t.Fatalf("upstream requests = %d, want 0", got)
	}
}

func TestDo_IdempotentSequenceCreateIsTheOnlyRetrySafeUnknown(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-release
	}))
	defer server.Close()
	defer close(release)
	client, err := New(Config{BaseURL: server.URL, Timeout: 20 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.do(t.Context(), request{
		Method:         http.MethodPost,
		Route:          "/sequences",
		Body:           []byte(`{"name":"plan","body":{}}`),
		IdempotencyKey: "create-replay-01",
	}, nil)
	if err == nil {
		t.Fatal("Do() error = nil, want timeout")
	}
	if result.Outcome != OutcomeUnknown || !result.RetrySafe {
		t.Fatalf("result = %+v, want unknown and retry-safe for keyed sequence create", result)
	}
}

func TestDo_PreservesRequestAndDecodesResponse(t *testing.T) {
	body := []byte("{ \"name\": \"M31\", \"body\": {\"$type\":\"TakeExposure\"} }")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/sequences" {
			t.Errorf("request = %s %s, want POST /api/v1/sequences", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("name"); got != "M31 test" {
			t.Errorf("query name = %q, want %q", got, "M31 test")
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("content type = %q, want application/json", got)
		}
		if got := r.Header.Get("Idempotency-Key"); got != "intent-01" {
			t.Errorf("idempotency key = %q, want intent-01", got)
		}
		if got := r.Header.Get("X-Request-ID"); got != "local-request-01" {
			t.Errorf("request id = %q, want local-request-01", got)
		}
		got, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if string(got) != string(body) {
			t.Errorf("request body = %q, want exact opaque bytes %q", got, body)
		}
		w.Header().Set("X-Request-ID", "ara-request-01")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"7db1118d-57d9-4657-9779-8e1e619b12c4"}`)
	}))
	defer server.Close()

	client, err := New(Config{BaseURL: server.URL + "/api/v1"})
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		ID string `json:"id"`
	}
	result, err := client.do(t.Context(), request{
		Method:         http.MethodPost,
		Route:          "/sequences",
		Query:          map[string][]string{"name": {"M31 test"}},
		Body:           body,
		IdempotencyKey: "intent-01",
		RequestID:      "local-request-01",
	}, &decoded)
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != OutcomeCompleted || result.Status != http.StatusCreated {
		t.Fatalf("result = %+v, want completed HTTP 201", result)
	}
	if result.RequestID != "ara-request-01" {
		t.Errorf("response request id = %q, want ara-request-01", result.RequestID)
	}
	if decoded.ID != "7db1118d-57d9-4657-9779-8e1e619b12c4" {
		t.Errorf("decoded id = %q", decoded.ID)
	}
}

func TestDo_EmptyAcceptedBodyAndSanitizedProblem(t *testing.T) {
	t.Run("empty accepted response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusAccepted)
		}))
		defer server.Close()
		client, err := New(Config{BaseURL: server.URL})
		if err != nil {
			t.Fatal(err)
		}
		result, err := client.do(t.Context(), request{Method: http.MethodPost, Route: "/server/emergency-stop"}, new(struct{}))
		if err != nil {
			t.Fatal(err)
		}
		if result.Outcome != OutcomeAccepted {
			t.Fatalf("outcome = %q, want %q", result.Outcome, OutcomeAccepted)
		}
	})

	t.Run("receipt remains acceptance", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{"operation_id":"receipt-01"}`)
		}))
		defer server.Close()
		client, err := New(Config{BaseURL: server.URL})
		if err != nil {
			t.Fatal(err)
		}
		result, err := client.do(t.Context(), request{Method: http.MethodPost, Route: "/sequences/{id}/start", PathParams: map[string]string{"id": "run-sequence"}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if result.Outcome != OutcomeAccepted || result.ReceiptID != "receipt-01" {
			t.Fatalf("result = %+v, want accepted receipt", result)
		}
	})

	t.Run("problem response redacts credentials", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"type":"about:blank","title":"conflict","detail":"Authorization: Bearer abc123, standalone Bearer exposed123, see https://user:pass@example.test/?token=private"}`)
		}))
		defer server.Close()
		client, err := New(Config{BaseURL: server.URL})
		if err != nil {
			t.Fatal(err)
		}
		result, err := client.do(t.Context(), request{Method: http.MethodPost, Route: "/server/connect"}, nil)
		if result.Outcome != OutcomeFailed {
			t.Errorf("outcome = %q, want %q", result.Outcome, OutcomeFailed)
		}
		var apiError *APIError
		if !errors.As(err, &apiError) {
			t.Fatalf("error = %v, want *APIError", err)
		}
		if strings.Contains(err.Error(), "abc123") || strings.Contains(err.Error(), "exposed123") || strings.Contains(err.Error(), "user:pass") || strings.Contains(err.Error(), "private") {
			t.Errorf("error exposes credentials: %v", err)
		}
	})
}

func TestDo_ReadRetriesAndMutationIsNotRetried(t *testing.T) {
	t.Run("transient read retry", func(t *testing.T) {
		var requests atomic.Int64
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if requests.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			_, _ = io.WriteString(w, `{"ok":true}`)
		}))
		defer server.Close()
		client, err := New(Config{BaseURL: server.URL, ReadRetries: 1})
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			OK bool `json:"ok"`
		}
		result, err := client.do(t.Context(), request{Method: http.MethodGet, Route: "/server/info"}, &body)
		if err != nil {
			t.Fatal(err)
		}
		if result.Outcome != OutcomeCompleted || !body.OK || requests.Load() != 2 {
			t.Fatalf("result=%+v body=%+v requests=%d", result, body, requests.Load())
		}
	})

	t.Run("transient mutation remains unknown", func(t *testing.T) {
		var requests atomic.Int64
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			requests.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer server.Close()
		client, err := New(Config{BaseURL: server.URL, ReadRetries: 2})
		if err != nil {
			t.Fatal(err)
		}
		result, err := client.do(t.Context(), request{
			Method:     http.MethodPost,
			Route:      "/sequences/{id}/start",
			PathParams: map[string]string{"id": "7db1118d-57d9-4657-9779-8e1e619b12c4"},
		}, nil)
		if err == nil || result.Outcome != OutcomeUnknown || result.RetrySafe || requests.Load() != 1 {
			t.Fatalf("result=%+v error=%v requests=%d", result, err, requests.Load())
		}
	})

	t.Run("mutation redirect is not followed", func(t *testing.T) {
		var requests atomic.Int64
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			if r.URL.Path == "/api/v1/target" {
				w.WriteHeader(http.StatusOK)
				return
			}
			http.Redirect(w, r, "/api/v1/target", http.StatusTemporaryRedirect)
		}))
		defer server.Close()
		client, err := New(Config{BaseURL: server.URL})
		if err != nil {
			t.Fatal(err)
		}
		result, err := client.do(t.Context(), request{Method: http.MethodPost, Route: "/server/connect"}, nil)
		if err == nil || result.Outcome != OutcomeUnknown || requests.Load() != 1 {
			t.Fatalf("result=%+v error=%v requests=%d, want one uncertain non-followed request", result, err, requests.Load())
		}
	})
}

func TestDo_CursorPageAndBoundedResponse(t *testing.T) {
	t.Run("preserves opaque cursor", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got := r.URL.Query().Get("cursor"); got != "opaque+cursor/with?reserved" {
				t.Errorf("cursor = %q", got)
			}
			if got := r.URL.Query().Get("limit"); got != "25" {
				t.Errorf("limit = %q, want 25", got)
			}
			_, _ = io.WriteString(w, `{"items":[{"id":"one"}],"next_cursor":"next","has_more":true}`)
		}))
		defer server.Close()
		client, err := New(Config{BaseURL: server.URL})
		if err != nil {
			t.Fatal(err)
		}
		var page Page[struct {
			ID string `json:"id"`
		}]
		result, err := client.do(t.Context(), request{
			Method: http.MethodGet,
			Route:  "/sequences",
			Query:  map[string][]string{"limit": {"25"}, "cursor": {"opaque+cursor/with?reserved"}},
		}, &page)
		if err != nil {
			t.Fatal(err)
		}
		if result.Outcome != OutcomeCompleted || !page.HasMore || page.NextCursor == nil || *page.NextCursor != "next" || len(page.Items) != 1 || page.Items[0].ID != "one" {
			t.Fatalf("result=%+v page=%+v", result, page)
		}
	})

	t.Run("rejects oversized response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"long":"response"}`)
		}))
		defer server.Close()
		client, err := New(Config{BaseURL: server.URL, MaxResponseBytes: 8})
		if err != nil {
			t.Fatal(err)
		}
		result, err := client.do(t.Context(), request{Method: http.MethodGet, Route: "/server/info"}, new(struct{}))
		var requestError *RequestError
		if !errors.As(err, &requestError) || requestError.Class != "response_too_large" || result.Outcome != OutcomeFailed {
			t.Fatalf("result=%+v error=%v, want bounded response error", result, err)
		}
	})
}

func TestListSequences_UsesBoundedCurrentAraContract(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if got := r.URL.Query().Get("limit"); got != "50" {
			t.Errorf("limit = %q, want default 50", got)
		}
		if got := r.URL.Query().Get("cursor"); got != "" {
			t.Errorf("cursor = %q, current Ara contract does not support cursor continuation", got)
		}
		_, _ = io.WriteString(w, `{"items":[],"next_cursor":null,"has_more":false}`)
	}))
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	page, result, err := client.ListSequences(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != OutcomeCompleted || page.HasMore || page.NextCursor != nil {
		t.Fatalf("result=%+v page=%+v", result, page)
	}
	if _, _, err := client.ListSequences(t.Context(), maxSequenceLimit+1); err == nil {
		t.Fatal("ListSequences() error = nil for an out-of-range limit")
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("upstream requests = %d, want 1", got)
	}
}

func TestListSequencesWithRequestIDPropagatesCorrelation(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Request-ID")
		_, _ = io.WriteString(w, `{"items":[],"next_cursor":null,"has_more":false}`)
	}))
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := client.ListSequencesWithRequestID(t.Context(), 7, "tool-request-123"); err != nil {
		t.Fatal(err)
	}
	if got != "tool-request-123" {
		t.Fatalf("Ara request ID = %q, want tool-request-123", got)
	}
}

func TestConnectWithRequestIDClaimsAraControlSession(t *testing.T) {
	const sessionID = "b15e5138-12f0-4c41-8a43-ed79ef527e12"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/server/connect" {
			t.Errorf("request = %s %s, want POST /api/v1/server/connect", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("X-Request-ID"); got != "control-request-01" {
			t.Errorf("request ID = %q, want control-request-01", got)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if got, want := string(body), `{"hostname":"ara-mcp","session_id":null}`; got != want {
			t.Errorf("request body = %s, want %s", got, want)
		}
		_, _ = io.WriteString(w, `{"session_id":"`+sessionID+`","hostname":"ara-mcp","connected_at":"2026-10-05T00:00:00Z"}`)
	}))
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}

	connected, result, err := client.ConnectWithRequestID(t.Context(), "ara-mcp", nil, "control-request-01")
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != OutcomeCompleted || connected.SessionID() != sessionID || connected.Hostname != "ara-mcp" {
		t.Fatalf("session claimed=%t hostname=%q outcome=%q, want completed Ara control session", connected.SessionID() == sessionID, connected.Hostname, result.Outcome)
	}
	encoded, err := json.Marshal(connected)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), sessionID) {
		t.Fatal("JSON-encoded control session exposed Ara's session capability")
	}
}

func TestDisconnectWithRequestIDReleasesAraControlSession(t *testing.T) {
	const sessionID = "b15e5138-12f0-4c41-8a43-ed79ef527e12"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/server/disconnect" {
			t.Errorf("request = %s %s, want POST /api/v1/server/disconnect", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("X-Request-ID"); got != "control-request-02" {
			t.Errorf("request ID = %q, want control-request-02", got)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if got, want := string(body), `{"session_id":"`+sessionID+`"}`; got != want {
			t.Errorf("request body = %s, want %s", got, want)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.DisconnectWithRequestID(t.Context(), ControlSession{sessionID: sessionID}, "control-request-02")
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != OutcomeCompleted || result.Status != http.StatusNoContent {
		t.Fatalf("result = %+v, want completed HTTP 204", result)
	}
}

func TestOpenControlWebSocketBindsSessionAndNegotiatesProtocol(t *testing.T) {
	type handshake struct {
		path      string
		sessionID string
		version   string
	}
	observed := make(chan handshake, 1)
	server := newSocketServer(func(w http.ResponseWriter, r *http.Request) {
		observed <- handshake{
			path: r.URL.Path, sessionID: r.Header.Get("X-Ara-Session"),
			version: r.Header.Get("X-Ara-WS-Version"),
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept WebSocket: %v", err)
			return
		}
		defer conn.CloseNow()
		if _, _, err := conn.Read(context.Background()); err == nil {
			t.Error("WebSocket read error = nil, want client close")
		}
	})
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	const sessionID = "b15e5138-12f0-4c41-8a43-ed79ef527e12"
	conn, err := client.OpenControlWebSocket(t.Context(), ControlSession{sessionID: sessionID})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "test complete")

	got := <-observed
	if got.path != "/api/v1/ws" || got.sessionID != sessionID || got.version != "1" {
		t.Fatalf("handshake = %+v, want path /api/v1/ws with bound session and protocol v1", got)
	}
}

func TestOpenControlWebSocketDoesNotForwardSessionOnRedirect(t *testing.T) {
	var redirected atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	const sessionID = "b15e5138-12f0-4c41-8a43-ed79ef527e12"
	_, err = client.OpenControlWebSocket(t.Context(), ControlSession{sessionID: sessionID})
	if err == nil || strings.Contains(err.Error(), sessionID) {
		t.Fatalf("OpenControlWebSocket() error = %v, want sanitized redirect rejection", err)
	}
	if got := redirected.Load(); got != 0 {
		t.Fatalf("redirect target requests = %d, want 0", got)
	}
}

func TestResumeControlWebSocketSendsLastSeenCursor(t *testing.T) {
	resumeFrame := make(chan string, 1)
	server := newSocketServer(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept WebSocket: %v", err)
			return
		}
		defer conn.CloseNow()
		_, payload, err := conn.Read(context.Background())
		if err != nil {
			t.Errorf("read resume frame: %v", err)
			return
		}
		resumeFrame <- string(payload)
	})
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	const sessionID = "b15e5138-12f0-4c41-8a43-ed79ef527e12"
	conn, err := client.OpenControlWebSocket(t.Context(), ControlSession{sessionID: sessionID})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if err := client.ResumeControlWebSocket(t.Context(), conn, "42"); err != nil {
		t.Fatal(err)
	}
	if got := <-resumeFrame; got != `{"resume_token":"42"}` {
		t.Fatalf("resume frame = %s, want token 42", got)
	}
}

func TestMaintainControlWebSocketAnswersAraHeartbeatAndRejectsTakeover(t *testing.T) {
	responses := make(chan string, 2)
	server := newSocketServer(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept WebSocket: %v", err)
			return
		}
		defer conn.CloseNow()
		ctx := context.Background()
		if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"ping"}`)); err != nil {
			t.Errorf("send Ara heartbeat: %v", err)
			return
		}
		if _, payload, err := conn.Read(ctx); err != nil {
			t.Errorf("read heartbeat response: %v", err)
			return
		} else {
			responses <- string(payload)
		}
		if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"connection.request","request_id":"takeover-01","from":"human"}`)); err != nil {
			t.Errorf("send takeover request: %v", err)
			return
		}
		if _, payload, err := conn.Read(ctx); err != nil {
			t.Errorf("read takeover response: %v", err)
		} else {
			responses <- string(payload)
		}
	})
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	const sessionID = "b15e5138-12f0-4c41-8a43-ed79ef527e12"
	conn, err := client.OpenControlWebSocket(t.Context(), ControlSession{sessionID: sessionID})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	heartbeats := make(chan time.Time, 1)
	done := make(chan error, 1)
	go func() {
		done <- client.MaintainControlWebSocket(ctx, conn, func(at time.Time) { heartbeats <- at }, nil)
	}()
	if got, want := <-responses, `{"type":"pong"}`; got != want {
		t.Fatalf("heartbeat response = %s, want %s", got, want)
	}
	if at := <-heartbeats; at.IsZero() {
		t.Fatal("heartbeat timestamp is zero")
	}
	if got, want := <-responses, `{"type":"connection.response","request_id":"takeover-01","action":"reject"}`; got != want {
		t.Fatalf("takeover response = %s, want %s", got, want)
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("MaintainControlWebSocket() error = nil after cancellation")
	}
}

func TestMaintainControlWebSocketDeliversAraEvents(t *testing.T) {
	server := newSocketServer(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept WebSocket: %v", err)
			return
		}
		defer conn.CloseNow()
		if err := conn.Write(t.Context(), websocket.MessageText, []byte(`{"type":"equipment.connected","ts":"2026-10-05T00:00:00Z","seq":7,"payload":{"device_type":"telescope","device_id":"dev-1","device_name":"EQ6-R","sequence_id":"seq-1","run_id":"run-2","state":"connected","instructions_completed":3,"instructions_total":9}}`)); err != nil {
			t.Errorf("write event: %v", err)
		}
		_, _, _ = conn.Read(t.Context())
	})
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := client.OpenControlWebSocket(t.Context(), ControlSession{sessionID: "b15e5138-12f0-4c41-8a43-ed79ef527e12"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan WebSocketEvent, 1)
	done := make(chan error, 1)
	go func() {
		done <- client.MaintainControlWebSocketWithEvents(ctx, conn, nil, nil, func(event WebSocketEvent) {
			events <- event
			cancel()
		})
	}()
	event := <-events
	if event.Type != "equipment.connected" || event.Seq != 7 || event.Timestamp != "2026-10-05T00:00:00Z" || event.DeviceType != "telescope" || event.DeviceID != "dev-1" || event.DeviceName != "EQ6-R" || event.SequenceID != "seq-1" || event.RunID != "run-2" || event.State != "connected" || event.InstructionsCompleted != 3 || event.InstructionsTotal != 9 {
		t.Fatalf("event = %+v", event)
	}
	if err := <-done; err == nil {
		t.Fatal("maintain returned nil after cancellation")
	}
}

func TestMaintainControlWebSocketKeepsEquipmentFaultContext(t *testing.T) {
	const faultTime = "2026-10-05T00:00:00Z"
	frames := []string{
		`{"type":"equipment.fault","ts":"` + faultTime + `","seq":8,"payload":{"device_type":"camera","device_id":"cam-1","device_name":"ASI2600","kind":"disconnect_streak","details":"three probes failed","detected_utc":"2026-10-05T00:00:00Z"}}`,
		`{"type":"equipment.fault_action_taken","ts":"` + faultTime + `","seq":9,"payload":{"device_type":"camera","device_id":"cam-1","device_name":"ASI2600","kind":"disconnect_streak","action":"reconnecting"}}`,
		`{"type":"equipment.state_changed","ts":"` + faultTime + `","seq":10,"payload":{"device_type":"camera","device_id":"cam-1","device_name":"ASI2600","state":"disconnected","removed":true}}`,
	}
	server := newSocketServer(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept WebSocket: %v", err)
			return
		}
		defer conn.CloseNow()
		for _, frame := range frames {
			if err := conn.Write(t.Context(), websocket.MessageText, []byte(frame)); err != nil {
				t.Errorf("write event: %v", err)
				return
			}
		}
		_, _, _ = conn.Read(t.Context())
	})
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := client.OpenControlWebSocket(t.Context(), ControlSession{sessionID: "b15e5138-12f0-4c41-8a43-ed79ef527e12"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan WebSocketEvent, len(frames))
	done := make(chan error, 1)
	go func() {
		done <- client.MaintainControlWebSocketWithEvents(ctx, conn, nil, nil, func(event WebSocketEvent) {
			events <- event
			if event.Seq == 10 {
				cancel()
			}
		})
	}()
	fault, action, removed := <-events, <-events, <-events
	if fault.Kind != "disconnect_streak" || fault.Details != "three probes failed" || fault.DetectedUTC != faultTime || fault.DeviceName != "ASI2600" {
		t.Fatalf("equipment fault context = %+v", fault)
	}
	if action.Action != "reconnecting" || action.DeviceID != "cam-1" {
		t.Fatalf("equipment fault action = %+v", action)
	}
	if !removed.Removed || removed.State != "disconnected" || removed.Timestamp != faultTime {
		t.Fatalf("equipment removal = %+v", removed)
	}
	if err := <-done; err == nil {
		t.Fatal("maintain returned nil after cancellation")
	}
}

func TestMaintainControlWebSocketKeepsExposureContext(t *testing.T) {
	const frame = `{"type":"camera.exposure_started","ts":"2026-10-06T16:00:00Z","seq":11,"payload":{"frame_id":"frame-01","exposure_sec":30,"started_utc":"2026-10-06T16:00:00Z","kind":"light","filter_name":"Ha"}}`
	server := newSocketServer(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept WebSocket: %v", err)
			return
		}
		defer conn.CloseNow()
		if err := conn.Write(t.Context(), websocket.MessageText, []byte(frame)); err != nil {
			t.Errorf("write event: %v", err)
		}
		_, _, _ = conn.Read(t.Context())
	})
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := client.OpenControlWebSocket(t.Context(), ControlSession{sessionID: "b15e5138-12f0-4c41-8a43-ed79ef527e12"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan WebSocketEvent, 1)
	done := make(chan error, 1)
	go func() {
		done <- client.MaintainControlWebSocketWithEvents(ctx, conn, nil, nil, func(event WebSocketEvent) {
			events <- event
			cancel()
		})
	}()
	event := <-events
	if event.Type != "camera.exposure_started" || event.Exposure == nil || event.Exposure.FrameID != "frame-01" || event.Exposure.ExposureSec == nil || *event.Exposure.ExposureSec != 30 || event.Exposure.Kind != "light" || event.Exposure.FilterName != "Ha" || event.Exposure.StartedUTC != "2026-10-06T16:00:00Z" {
		t.Fatalf("exposure event = %+v", event)
	}
	if err := <-done; err == nil {
		t.Fatal("maintain returned nil after cancellation")
	}
}

func TestMaintainControlWebSocketKeepsGuiderStepContext(t *testing.T) {
	const frame = `{"type":"guider.step","ts":"2026-10-06T16:00:01Z","seq":12,"payload":{"frame":42,"time_sec":12.5,"ra_raw_px":0.75,"dec_raw_px":-0.25,"ra_arcsec":1.5,"dec_arcsec":-0.5,"ra_duration_ms":120,"dec_duration_ms":-40,"pixel_scale_arcsec":2,"star_mass":5000,"snr":18}}`
	server := newSocketServer(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept WebSocket: %v", err)
			return
		}
		defer conn.CloseNow()
		if err := conn.Write(t.Context(), websocket.MessageText, []byte(frame)); err != nil {
			t.Errorf("write event: %v", err)
		}
		_, _, _ = conn.Read(t.Context())
	})
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := client.OpenControlWebSocket(t.Context(), ControlSession{sessionID: "b15e5138-12f0-4c41-8a43-ed79ef527e12"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan WebSocketEvent, 1)
	done := make(chan error, 1)
	go func() {
		done <- client.MaintainControlWebSocketWithEvents(ctx, conn, nil, nil, func(event WebSocketEvent) {
			events <- event
			cancel()
		})
	}()
	event := <-events
	if event.Type != "guider.step" || event.Guider == nil || event.Guider.Frame == nil || *event.Guider.Frame != 42 || event.Guider.RARawPX == nil || *event.Guider.RARawPX != 0.75 || event.Guider.DecDurationMS == nil || *event.Guider.DecDurationMS != -40 || event.Guider.SNR == nil || *event.Guider.SNR != 18 {
		t.Fatalf("guider event = %+v", event)
	}
	if err := <-done; err == nil {
		t.Fatal("maintain returned nil after cancellation")
	}
}

func TestMaintainControlWebSocketKeepsAutofocusContext(t *testing.T) {
	const frame = `{"type":"autofocus.step_complete","ts":"2026-10-06T16:00:02Z","seq":13,"payload":{"step_index":4,"phase":"fine","position":1200,"hfr":2.35,"stars":87,"kept":true,"total_steps":9}}`
	server := newSocketServer(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept WebSocket: %v", err)
			return
		}
		defer conn.CloseNow()
		if err := conn.Write(t.Context(), websocket.MessageText, []byte(frame)); err != nil {
			t.Errorf("write event: %v", err)
		}
		_, _, _ = conn.Read(t.Context())
	})
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := client.OpenControlWebSocket(t.Context(), ControlSession{sessionID: "b15e5138-12f0-4c41-8a43-ed79ef527e12"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan WebSocketEvent, 1)
	done := make(chan error, 1)
	go func() {
		done <- client.MaintainControlWebSocketWithEvents(ctx, conn, nil, nil, func(event WebSocketEvent) {
			events <- event
			cancel()
		})
	}()
	event := <-events
	if event.Type != "autofocus.step_complete" || event.Autofocus == nil || event.Autofocus.StepIndex == nil || *event.Autofocus.StepIndex != 4 || event.Autofocus.Phase != "fine" || event.Autofocus.Position == nil || *event.Autofocus.Position != 1200 || event.Autofocus.HFR == nil || *event.Autofocus.HFR != 2.35 || event.Autofocus.Kept == nil || !*event.Autofocus.Kept {
		t.Fatalf("autofocus event = %+v", event)
	}
	if err := <-done; err == nil {
		t.Fatal("maintain returned nil after cancellation")
	}
}

func TestMaintainControlWebSocketKeepsExposureGuiderAndAutofocusLifecycleDetails(t *testing.T) {
	frames := []string{
		`{"type":"camera.exposure_complete","ts":"2026-10-06T16:00:03Z","seq":14,"payload":{"frame_id":"frame-02","exposure_sec":30,"started_utc":"2026-10-06T16:00:00Z","kind":"light","elapsed_ms":30120}}`,
		`{"type":"guider.event","ts":"2026-10-06T16:00:04Z","seq":15,"payload":{"kind":"star_lost","frame":43,"distance_px":2.5,"status":2,"error":"guide star lost"}}`,
		`{"type":"autofocus.completed","ts":"2026-10-06T16:00:05Z","seq":16,"payload":{"mode":"classic","final_position":1200,"final_hfr":2.1,"duration_seconds":84.5,"probes":9}}`,
		`{"type":"autofocus.collimation_verdict","ts":"2026-10-06T16:00:06Z","seq":17,"payload":{"severity":"warning","offset_percent":12.5,"direction_degrees":90,"stars_used":37}}`,
	}
	server := newSocketServer(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept WebSocket: %v", err)
			return
		}
		defer conn.CloseNow()
		for _, frame := range frames {
			if err := conn.Write(t.Context(), websocket.MessageText, []byte(frame)); err != nil {
				t.Errorf("write event: %v", err)
				return
			}
		}
		_, _, _ = conn.Read(t.Context())
	})
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := client.OpenControlWebSocket(t.Context(), ControlSession{sessionID: "b15e5138-12f0-4c41-8a43-ed79ef527e12"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan WebSocketEvent, len(frames))
	done := make(chan error, 1)
	go func() {
		done <- client.MaintainControlWebSocketWithEvents(ctx, conn, nil, nil, func(event WebSocketEvent) {
			events <- event
			if event.Seq == 17 {
				cancel()
			}
		})
	}()
	exposure, guider, autofocus, collimation := <-events, <-events, <-events, <-events
	if exposure.Exposure == nil || exposure.Exposure.ElapsedMS == nil || *exposure.Exposure.ElapsedMS != 30120 {
		t.Fatalf("exposure completion = %+v", exposure)
	}
	if guider.Guider == nil || guider.Guider.Kind != "star_lost" || guider.Guider.Error != "guide star lost" || guider.Guider.DistancePX == nil || *guider.Guider.DistancePX != 2.5 {
		t.Fatalf("guider session event = %+v", guider)
	}
	if autofocus.Autofocus == nil || autofocus.Autofocus.Mode != "classic" || autofocus.Autofocus.FinalPosition == nil || *autofocus.Autofocus.FinalPosition != 1200 || autofocus.Autofocus.FinalHFR == nil || *autofocus.Autofocus.FinalHFR != 2.1 || autofocus.Autofocus.Probes == nil || *autofocus.Autofocus.Probes != 9 {
		t.Fatalf("autofocus completion = %+v", autofocus)
	}
	if collimation.Autofocus == nil || collimation.Autofocus.Severity != "warning" || collimation.Autofocus.StarsUsed == nil || *collimation.Autofocus.StarsUsed != 37 || collimation.Autofocus.DirectionDegrees == nil || *collimation.Autofocus.DirectionDegrees != 90 {
		t.Fatalf("autofocus collimation verdict = %+v", collimation)
	}
	if err := <-done; err == nil {
		t.Fatal("maintain returned nil after cancellation")
	}
}

func TestMaintainControlWebSocketMarksMalformedAndOversizedKnownEventsAsGaps(t *testing.T) {
	frames := []string{
		`{"type":"guider.step","ts":"2026-10-06T16:00:03Z","seq":14,"payload":{"ra_raw_px":"not-a-number"}}`,
		`{"type":"autofocus.step_complete","ts":"2026-10-06T16:00:04Z","seq":15,"payload":{"hfr":1000000001}}`,
	}
	server := newSocketServer(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept WebSocket: %v", err)
			return
		}
		defer conn.CloseNow()
		for _, frame := range frames {
			if err := conn.Write(t.Context(), websocket.MessageText, []byte(frame)); err != nil {
				t.Errorf("write event: %v", err)
				return
			}
		}
		_, _, _ = conn.Read(t.Context())
	})
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := client.OpenControlWebSocket(t.Context(), ControlSession{sessionID: "b15e5138-12f0-4c41-8a43-ed79ef527e12"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan WebSocketEvent, len(frames))
	done := make(chan error, 1)
	go func() {
		done <- client.MaintainControlWebSocketWithEvents(ctx, conn, nil, nil, func(event WebSocketEvent) {
			events <- event
			if event.Seq == 15 {
				cancel()
			}
		})
	}()
	for sequence := int64(14); sequence <= 15; sequence++ {
		select {
		case event := <-events:
			if event.Type != "ara.event_gap" || !event.Gap || event.Seq != sequence {
				t.Fatalf("invalid event projection = %+v, want gap at sequence %d", event, sequence)
			}
		case <-time.After(time.Second):
			t.Fatalf("invalid known event at sequence %d did not produce a gap", sequence)
		}
	}
	if err := <-done; err == nil {
		t.Fatal("maintain returned nil after cancellation")
	}
}

func TestMaintainControlWebSocketMarksOversizedDeviceIdentityAsGap(t *testing.T) {
	server := newSocketServer(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept WebSocket: %v", err)
			return
		}
		defer conn.CloseNow()
		payload := `{"type":"equipment.connected","seq":9,"payload":{"device_type":"camera","device_id":"camera-1","device_name":"` + strings.Repeat("x", 257) + `","state":"connected"}}`
		if err := conn.Write(t.Context(), websocket.MessageText, []byte(payload)); err != nil {
			t.Errorf("write event: %v", err)
		}
		_, _, _ = conn.Read(t.Context())
	})
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := client.OpenControlWebSocket(t.Context(), ControlSession{sessionID: "b15e5138-12f0-4c41-8a43-ed79ef527e12"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan WebSocketEvent, 1)
	done := make(chan error, 1)
	go func() {
		done <- client.MaintainControlWebSocketWithEvents(ctx, conn, nil, nil, func(event WebSocketEvent) {
			events <- event
			cancel()
		})
	}()
	event := <-events
	if event.Type != "ara.event_gap" || !event.Gap || event.Seq != 9 || event.DeviceName != "" {
		t.Fatalf("oversized identity event = %+v; want a bounded gap marker", event)
	}
	if err := <-done; err == nil {
		t.Fatal("maintain returned nil after cancellation")
	}
}

func TestMaintainControlWebSocketReportsExpiredResumeAsGap(t *testing.T) {
	server := newSocketServer(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept WebSocket: %v", err)
			return
		}
		defer conn.CloseNow()
		if _, _, err := conn.Read(t.Context()); err != nil {
			t.Errorf("read resume request: %v", err)
			return
		}
		if err := conn.Write(t.Context(), websocket.MessageText, []byte(`{"resumed":false,"code":"resume_token_expired"}`)); err != nil {
			t.Errorf("write resume response: %v", err)
			return
		}
		_, _, _ = conn.Read(t.Context())
	})
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := client.OpenControlWebSocket(t.Context(), ControlSession{sessionID: "b15e5138-12f0-4c41-8a43-ed79ef527e12"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if err := client.ResumeControlWebSocket(t.Context(), conn, "42"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	gaps := make(chan WebSocketEvent, 1)
	done := make(chan error, 1)
	go func() {
		done <- client.MaintainControlWebSocketWithEvents(ctx, conn, nil, nil, func(event WebSocketEvent) {
			gaps <- event
			cancel()
		})
	}()
	gap := <-gaps
	if !gap.Gap || gap.Type != "ara.resume_gap" {
		t.Fatalf("resume observation = %+v", gap)
	}
	if err := <-done; err == nil {
		t.Fatal("maintain returned nil after cancellation")
	}
}

func TestDo_RecordsSanitizedMetricsAndTraceForDecodeFailure(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	meterProvider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	defer func() {
		if err := meterProvider.Shutdown(t.Context()); err != nil {
			t.Errorf("shutdown meter provider: %v", err)
		}
	}()
	spanRecorder := tracetest.NewSpanRecorder()
	tracerProvider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spanRecorder))
	defer func() {
		if err := tracerProvider.Shutdown(t.Context()); err != nil {
			t.Errorf("shutdown tracer provider: %v", err)
		}
	}()

	var traceparentCount atomic.Int64
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Traceparent") != "" {
			traceparentCount.Add(1)
		}
		if r.URL.Path == "/api/v1/server/state" {
			<-release
			return
		}
		_, _ = io.WriteString(w, `{"unexpected":`)
	}))
	defer server.Close()
	defer close(release)
	client, err := New(Config{
		BaseURL: server.URL,
		Timeout: 20 * time.Millisecond,
		Meter:   meterProvider.Meter("test"),
		Tracer:  tracerProvider.Tracer("test"),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, parent := tracerProvider.Tracer("caller").Start(t.Context(), "tool-call")
	parentContext := parent.SpanContext()
	var decoded struct {
		OK bool `json:"ok"`
	}
	result, err := client.do(ctx, request{
		Method: http.MethodGet,
		Route:  "/sequences/{id}",
		PathParams: map[string]string{
			"id": "7db1118d-57d9-4657-9779-8e1e619b12c4",
		},
	}, &decoded)
	var requestError *RequestError
	if !errors.As(err, &requestError) || requestError.Class != "decode" || result.Outcome != OutcomeFailed {
		t.Fatalf("result=%+v error=%v, want failed decode", result, err)
	}
	if traceparentCount.Load() != 1 {
		t.Fatalf("requests with traceparent = %d, want 1", traceparentCount.Load())
	}
	_, err = client.do(ctx, request{Method: http.MethodGet, Route: "/server/state"}, nil)
	if !errors.As(err, &requestError) || requestError.Class != "timeout" {
		t.Fatalf("deadline error = %v, want timeout RequestError", err)
	}
	if traceparentCount.Load() != 2 {
		t.Fatalf("requests with traceparent = %d, want 2", traceparentCount.Load())
	}
	parent.End()

	spans := spanRecorder.Ended()
	var clientSpan bool
	var templatedRouteSeen bool
	for _, span := range spans {
		if span.Name() != "ara.http.request" {
			continue
		}
		clientSpan = true
		if span.Parent().SpanID() != parentContext.SpanID() || span.Parent().TraceID() != parentContext.TraceID() {
			t.Error("client span is not a child of the caller span")
		}
		for _, attr := range span.Attributes() {
			if attr.Key == "http.route" {
				route := attr.Value.AsString()
				if route == "/sequences/{id}" {
					templatedRouteSeen = true
				} else if route != "/server/state" {
					t.Errorf("span route = %q, want normalized route", route)
				}
			}
		}
	}
	if !clientSpan {
		t.Fatal("missing Ara request span")
	}
	if !templatedRouteSeen {
		t.Fatal("span omitted the route template")
	}

	var metrics metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &metrics); err != nil {
		t.Fatal(err)
	}
	var requestCount, durationCount uint64
	errorCounts := make(map[string]uint64)
	for _, scope := range metrics.ScopeMetrics {
		for _, recorded := range scope.Metrics {
			switch recorded.Name {
			case "ara.http.requests":
				data, ok := recorded.Data.(metricdata.Sum[int64])
				if !ok {
					t.Fatalf("request metric data = %T", recorded.Data)
				}
				for _, point := range data.DataPoints {
					requestCount += uint64(point.Value)
					value, ok := point.Attributes.Value(attribute.Key("error.type"))
					if !ok {
						t.Error("request metric missing error.type")
					} else {
						errorCounts[value.AsString()] += uint64(point.Value)
					}
				}
			case "ara.http.request.duration":
				data, ok := recorded.Data.(metricdata.Histogram[float64])
				if !ok {
					t.Fatalf("duration metric data = %T", recorded.Data)
				}
				for _, point := range data.DataPoints {
					durationCount += point.Count
				}
			}
		}
	}
	if requestCount != 2 || durationCount != 2 || errorCounts["decode"] != 1 || errorCounts["timeout"] != 1 {
		t.Fatalf("request count=%d duration count=%d error counts=%v, want two measurements, one decode and one timeout", requestCount, durationCount, errorCounts)
	}
}

func TestRefusalExtensions(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, want string
	}{
		{400, `{"title":"invalid","reason":"capture-settings-unsupported"}`, "capture-settings-unsupported"},
		{409, `{"title":"store_unavailable"}`, "store_unavailable"},
		{409, `{"title":"busy","reason":"polar-align-moving-mount"}`, "polar-align-moving-mount"},
		{400, `{"title":"invalid","reason":{"token":"private"}}`, ""},
		{409, `{"title":"busy","reason":"Bearer secret"}`, ""},
		{500, `{"title":"failure","reason":"camera-busy"}`, ""},
	} {
		e := parseAPIError(tc.status, []byte(tc.body))
		got := ""
		if e.Refusal != nil {
			got = e.Refusal.Reason
		}
		if got != tc.want || e.Title == "" {
			t.Errorf("problem = %+v, want reason %q", e, tc.want)
		}
	}
}

func checkEvent(t *testing.T, frame string, wants ...string) string {
	t.Helper()
	frames := []string{frame}
	server := newSocketServer(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept WebSocket: %v", err)
			return
		}
		defer conn.CloseNow()
		for _, frame := range frames {
			if err := conn.Write(t.Context(), websocket.MessageText, []byte(frame)); err != nil {
				t.Errorf("write event: %v", err)
				return
			}
		}
		_, _, _ = conn.Read(t.Context())
	})
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := client.OpenControlWebSocket(t.Context(), ControlSession{sessionID: "b15e5138-12f0-4c41-8a43-ed79ef527e12"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	var encoded []byte
	_ = client.MaintainControlWebSocketWithEvents(ctx, conn, nil, nil, func(event WebSocketEvent) {
		encoded, err = json.Marshal(event)
		cancel()
	})
	for _, want := range wants {
		if err != nil || !strings.Contains(string(encoded), want) || strings.Contains(string(encoded), "secret") {
			t.Fatalf("event %s want %s, %v", encoded, want, err)
		}
	}
	return string(encoded)
}

func TestSequenceReason(t *testing.T) {
	checkEvent(t, `{"type":"sequence.failed","seq":21,"payload":{"reason_code":"instruction_failed","reason_text":"bad token=secret","current_instruction_progress":0,"plan_frames_done":2,"stop_after_frame":false,"current_block_name":"Flats","meridian_flip":{"state":"waiting","target":"M31"},"meridian_wait_seconds_left":3}}`, `"reason_code":"instruction_failed"`, "Flats", "M31", `"stop_after_frame":false`, `"current_instruction_progress":0`, "redacted")
}
func TestMountLimit(t *testing.T) {
	checkEvent(t, `{"type":"telescope.limit_reached","seq":22,"payload":{"limit":"stop_before_meridian","tracking_stopped":false,"minutes":-5,"runs_paused":0}}`, "ara.event_gap")
	checkEvent(t, `{"type":"telescope.limit_reached","seq":22,"payload":{"limit":"stop_before_meridian","minutes":0,"tracking_stopped":false,"runs_paused":0,"detail":"limit"}}`, `"minutes":0`, `"tracking_stopped":false`, `"runs_paused":0`)
	checkEvent(t, `{"type":"telescope.limit_reached","seq":22,"payload":{"limit":"stop_before_meridian"}}`, "ara.event_gap")
	checkEvent(t, `{"type":"telescope.limit_reached","seq":22,"payload":{"limit":"stop_before_meridian","tracking_stopped":null,"minutes":1,"runs_paused":0}}`, "ara.event_gap")
	checkEvent(t, `{"type":"telescope.limit_reached","seq":22,"payload":{"limit":"stop_before_meridian","minutes":5,"tracking_stopped":false,"runs_paused":1,"detail":"tracking lost"}}`, "stop_before_meridian", `"tracking_stopped":false`, "tracking lost")
}
func TestGuideCompletion(t *testing.T) {
	checkEvent(t, `{"type":"guider.dither_complete","seq":25,"payload":{"ok":false}}`, `"ok":false`)
	checkEvent(t, `{"type":"guider.dither_complete","seq":26,"payload":{"ok":null}}`, "ara.event_gap")
	checkEvent(t, `{"type":"guider.dither_complete","seq":27,"payload":{}}`, "ara.event_gap")
	checkEvent(t, `{"type":"guider.operation_complete","seq":23,"payload":{"operation_id":"op-1","operation":"guider.start","ok":false,"error":"failed token=secret"}}`, "op-1", "guider.start", `"ok":false`, "redacted")
	checkEvent(t, `{"type":"guider.operation_complete","seq":24,"payload":{"operation_id":"op-1","operation":" ","ok":true}}`, "ara.event_gap")
}
func TestEndNightProgress(t *testing.T) {
	checkEvent(t, `{"type":"end_night.progress","seq":24,"payload":{"state":"running","step":"park","step_state":"failed","detail":"park refused","cancellable":true}}`, "park refused", "failed", "cancellable")
}
func TestManualSwap(t *testing.T) {
	checkEvent(t, `{"type":"equipment.filter_wheel.manual_swap","seq":25,"payload":{"pending_slot":0,"pending_name":"Ha","current_slot":1,"current_name":"R"}}`, `"pending_slot":0`, "Ha", "current_name")
}

// httptest.Server.Close does not wait for hijacked WebSocket connections.
// Wait for handler assertions before the test context is cancelled.
type socketServer struct {
	*httptest.Server
	handlers sync.WaitGroup
}

func newSocketServer(handle http.HandlerFunc) *socketServer {
	s := new(socketServer)
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.handlers.Add(1)
		defer s.handlers.Done()
		handle(w, r)
	}))
	return s
}

func (s *socketServer) Close() {
	s.Server.Close()
	s.handlers.Wait()
}

func TestPolarStages(t *testing.T) {
	checkEvent(t, `{"type":"polar_align.correction","seq":30,"payload":{"state":"stopped","cause":"stop_not_confirmed"}}`, "stopped", "stop_not_confirmed")
	checkEvent(t, `{"type":"polar_align.stage","seq":31,"payload":{"stage":"checking","check_solves_done":1}}`, "checking", "check_solves_done")
	checkEvent(t, `{"type":"polar_align.correction","seq":32,"payload":{"axis":"altitude","arcmin":-0.3}}`, "altitude", "-0.3")
	checkEvent(t, `{"type":"polar_align.checked","seq":33,"payload":{"verdict":"fair","fine_error_arcmin":0.1,"total_error_arcmin":12}}`, "fair", `"fine_error_arcmin":0.1`, `"total_error_arcmin":12`)
}

func TestTrackingEvents(t *testing.T) {
	checkEvent(t, `{"type":"tracking_probe.started","seq":34,"payload":{"target":"M31","prior_seconds":12}}`, "M31", "prior_seconds")
	checkEvent(t, `{"type":"tracking_probe.rung_complete","seq":35,"payload":{"rung_index":0,"usable":false,"passed":false}}`, `"usable":false`, `"passed":false`)
	checkEvent(t, `{"type":"tracking_probe.rung_complete","seq":35,"payload":{"rung_index":0,"usable":true,"passed":false}}`, `"usable":true`, `"passed":false`)
	legacy := checkEvent(t, `{"type":"tracking_probe.rung_complete","seq":35,"payload":{"rung_index":0,"exposure_seconds":12,"passed":false}}`, "rung_index", `"passed":false`)
	if strings.Contains(legacy, `"usable"`) {
		t.Fatalf("invented usability in legacy event: %s", legacy)
	}
	checkEvent(t, `{"type":"tracking_probe.completed","seq":36,"payload":{"ceiling_seconds":8,"source":"prior"}}`, "ceiling_seconds", "prior")
	checkEvent(t, `{"type":"profile.updated","seq":37,"payload":{"section":"optics"}}`, "optics")
}
