package xui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"expotun-base/internal/panel"
)

func testClient(t *testing.T, server *httptest.Server) *Client {
	t.Helper()
	c, err := New(Config{BaseURL: server.URL, Token: "test-token", InboundID: 7})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

func requireAuth(t *testing.T, r *http.Request) {
	t.Helper()
	if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
		t.Fatalf("Authorization = %q", got)
	}
}

func TestNewValidation(t *testing.T) {
	tests := []Config{
		{},
		{BaseURL: "not-a-url", Token: "x", InboundID: 1},
		{BaseURL: "https://panel.test", InboundID: 1},
		{BaseURL: "https://panel.test", Token: "x"},
	}
	for i, cfg := range tests {
		if _, err := New(cfg); err == nil {
			t.Errorf("case %d: expected validation error", i)
		}
	}
}

func TestCreateClient(t *testing.T) {
	var created bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requireAuth(t, r)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/panel/api/clients/get/device@example.test":
			if !created {
				writeJSON(w, 200, `{"success":true,"obj":null}`)
				return
			}
			writeJSON(w, 200, `{"success":true,"obj":{"email":"device@example.test","enable":true,"expiryTime":1893456000000}}`)
		case r.Method == http.MethodPost && r.URL.Path == "/panel/api/clients/add":
			var body struct {
				Client     map[string]any `json:"client"`
				InboundIDs []int64        `json:"inboundIds"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body.Client["email"] != "device@example.test" {
				t.Errorf("client payload = %#v", body.Client)
			}
			if body.Client["expiryTime"] != float64(1893456000000) {
				t.Errorf("expiryTime = %#v", body.Client["expiryTime"])
			}
			if len(body.InboundIDs) != 1 || body.InboundIDs[0] != 7 {
				t.Errorf("inboundIds = %#v", body.InboundIDs)
			}
			created = true
			writeJSON(w, 200, `{"success":true,"obj":{}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/panel/api/clients/links/device@example.test":
			writeJSON(w, 200, `{"success":true,"obj":["vless://uuid@host:443#device"]}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := testClient(t, server)
	expires := time.UnixMilli(1893456000000)
	got, err := c.CreateClient(context.Background(), panel.CreateRequest{Name: "device@example.test", ExpiresAt: expires})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "device@example.test" || got.Link != "vless://uuid@host:443#device" {
		t.Fatalf("CreateClient = %#v", got)
	}
}

func TestCreateClientDoesNotDuplicate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requireAuth(t, r)
		if r.Method == http.MethodGet {
			writeJSON(w, 200, `{"success":true,"obj":{"email":"same"}}`)
			return
		}
		t.Errorf("unexpected mutation: %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()
	c := testClient(t, server)
	if _, err := c.CreateClient(context.Background(), panel.CreateRequest{Name: "same"}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
}

func TestGetClient(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requireAuth(t, r)
		switch r.URL.Path {
		case "/panel/api/clients/get/user":
			writeJSON(w, 200, `{"success":true,"obj":{"email":"user","enable":true,"expiryTime":1893456000000}}`)
		case "/panel/api/clients/traffic/user":
			writeJSON(w, 200, `{"success":true,"obj":{"up":123,"down":456,"lastOnline":1735689600000}}`)
		case "/panel/api/clients/onlines":
			writeJSON(w, 200, `{"success":true,"obj":["user"]}`)
		case "/panel/api/clients/hwids/user":
			writeJSON(w, 200, `{"success":true,"obj":[{"fingerprint":"abcd","userAgent":"Happ/1","deviceOs":"android","deviceModel":"Pixel","lastSeen":1735689600000}]}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := testClient(t, server)
	got, err := c.GetClient(context.Background(), "user")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Enabled || !got.Online || got.Upload != 123 || got.Download != 456 {
		t.Fatalf("unexpected client info: %#v", got)
	}
	if got.ExpiresAt.UnixMilli() != 1893456000000 || got.LastOnline.UnixMilli() != 1735689600000 {
		t.Fatalf("unexpected dates: %#v", got)
	}
	if len(got.Devices) != 1 || got.Devices[0].Fingerprint != "abcd" || got.Devices[0].Model != "Pixel" {
		t.Fatalf("unexpected devices: %#v", got.Devices)
	}
}

func TestSetExpiryVerifiesState(t *testing.T) {
	var expiry int64 = 1000
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requireAuth(t, r)
		switch r.URL.Path {
		case "/panel/api/clients/get/u":
			writeJSON(w, 200, fmt.Sprintf(`{"success":true,"obj":{"email":"u","expiryTime":%d}}`, expiry))
		case "/panel/api/clients/update/u":
			var body map[string]int64
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			expiry = body["expiryTime"]
			writeJSON(w, 200, `{"success":true,"obj":null}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := testClient(t, server)
	target := time.UnixMilli(9876543210)
	if err := c.SetExpiry(context.Background(), "u", target); err != nil {
		t.Fatal(err)
	}
	if expiry != target.UnixMilli() {
		t.Fatalf("expiry = %d", expiry)
	}
}

func TestSetExpiryReturnsVerificationMismatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requireAuth(t, r)
		if r.URL.Path == "/panel/api/clients/get/u" {
			writeJSON(w, 200, `{"success":true,"obj":{"email":"u","expiryTime":1000}}`)
			return
		}
		if r.URL.Path == "/panel/api/clients/update/u" {
			writeJSON(w, 200, `{"success":true}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	c := testClient(t, server)
	if err := c.SetExpiry(context.Background(), "u", time.UnixMilli(2000)); err == nil || !strings.Contains(err.Error(), "verification failed") {
		t.Fatalf("expected verification error, got %v", err)
	}
}

func TestDeleteClientVerifiesAbsence(t *testing.T) {
	deleted := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requireAuth(t, r)
		switch r.URL.Path {
		case "/panel/api/clients/get/u":
			if deleted {
				writeJSON(w, 200, `{"success":true,"obj":null}`)
			} else {
				writeJSON(w, 200, `{"success":true,"obj":{"email":"u"}}`)
			}
		case "/panel/api/clients/del/u":
			deleted = true
			writeJSON(w, 200, `{"success":true}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := testClient(t, server)
	if err := c.DeleteClient(context.Background(), "u"); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteClientDoesNotHideServerError(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requireAuth(t, r)
		calls++
		if calls == 1 {
			writeJSON(w, 200, `{"success":true,"obj":{"email":"u"}}`)
			return
		}
		writeJSON(w, 500, `panel failure`)
	}))
	defer server.Close()
	c := testClient(t, server)
	err := c.DeleteClient(context.Background(), "u")
	if err == nil {
		t.Fatal("expected delete error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 500 {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStatusAndLogs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requireAuth(t, r)
		switch r.URL.Path {
		case "/panel/api/server/status":
			writeJSON(w, 200, `{"success":true,"obj":{"panelVersion":"3.8.0","uptime":3600,"xray":{"state":"running"},"netTraffic":{"sent":100,"recv":200}}}`)
		case "/panel/api/server/logs/2":
			if r.Method != http.MethodPost {
				t.Errorf("logs method = %s", r.Method)
			}
			if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
				t.Errorf("logs content type = %s", r.Header.Get("Content-Type"))
			}
			writeJSON(w, 200, `{"success":true,"obj":["line 1","line 2"]}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := testClient(t, server)
	status, err := c.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.PanelVersion != "3.8.0" || status.XrayState != "running" || status.Upload != 100 || status.Download != 200 || status.Uptime != time.Hour {
		t.Fatalf("status = %#v", status)
	}
	logs, err := c.Logs(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 2 || logs[1] != "line 2" {
		t.Fatalf("logs = %#v", logs)
	}
}

func TestHTTPAndAPIErrorsAreDistinct(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/panel/api/server/status" {
			writeJSON(w, 200, `{"success":false,"msg":"maintenance"}`)
			return
		}
		writeJSON(w, 401, `unauthorized`)
	}))
	defer server.Close()
	c := testClient(t, server)
	_, err := c.Status(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Kind != "rejected" {
		t.Fatalf("expected API rejection, got %v", err)
	}
	_, err = c.request(context.Background(), http.MethodGet, "server/other", nil, nil)
	if !errors.As(err, &apiErr) || apiErr.Kind != "unauthorized" {
		t.Fatalf("expected HTTP auth error, got %v", err)
	}
}
