// Package xui implements panel.Panel for 3x-ui 3.x using its Bearer-token Clients API.
package xui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"expotun-base/internal/panel"
)

const apiPrefix = "/panel/api"

var ErrNotFound = errors.New("3x-ui client not found")

type Config struct {
	BaseURL    string
	Token      string
	InboundID  int64
	HTTPClient *http.Client
}

type Client struct {
	baseURL   *url.URL
	token     string
	inboundID int64
	http      *http.Client
}

type APIError struct {
	Endpoint   string
	StatusCode int
	Kind       string
	Message    string
	Err        error
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("3x-ui %s (%s, HTTP %d): %s", e.Endpoint, e.Kind, e.StatusCode, e.Message)
	}
	if e.Err != nil {
		return fmt.Sprintf("3x-ui %s (%s): %v", e.Endpoint, e.Kind, e.Err)
	}
	return fmt.Sprintf("3x-ui %s (%s, HTTP %d)", e.Endpoint, e.Kind, e.StatusCode)
}
func (e *APIError) Unwrap() error        { return e.Err }
func (e *APIError) Is(target error) bool { return target == ErrNotFound && e.Kind == "not_found" }

type envelope struct {
	Success *bool           `json:"success"`
	Msg     string          `json:"msg"`
	Obj     json.RawMessage `json:"obj"`
}

func New(cfg Config) (*Client, error) {
	raw := strings.TrimSpace(cfg.BaseURL)
	if raw == "" {
		return nil, errors.New("3x-ui base URL is required")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("invalid 3x-ui base URL %q", cfg.BaseURL)
	}
	if strings.TrimSpace(cfg.Token) == "" {
		return nil, errors.New("3x-ui API token is required")
	}
	if cfg.InboundID <= 0 {
		return nil, errors.New("3x-ui inbound ID must be positive")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery, u.Fragment = "", ""
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{baseURL: u, token: cfg.Token, inboundID: cfg.InboundID, http: hc}, nil
}

func (c *Client) endpoint(path string) string {
	u := *c.baseURL
	u.Path = strings.TrimRight(c.baseURL.Path, "/") + apiPrefix + "/" + strings.TrimLeft(path, "/")
	return u.String()
}

func (c *Client) request(ctx context.Context, method, path string, body any, form url.Values) (json.RawMessage, error) {
	var reader io.Reader
	contentType := ""
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encode 3x-ui request: %w", err)
		}
		reader, contentType = bytes.NewReader(b), "application/json"
	} else if form != nil {
		reader, contentType = strings.NewReader(form.Encode()), "application/x-www-form-urlencoded"
	}
	endpoint := c.endpoint(path)
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, fmt.Errorf("build 3x-ui request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		kind := "network"
		if errors.Is(err, context.DeadlineExceeded) {
			kind = "timeout"
		}
		return nil, &APIError{Endpoint: path, Kind: kind, Err: err}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, &APIError{Endpoint: path, StatusCode: resp.StatusCode, Kind: "read_response", Err: err}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		kind := "http_error"
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			kind = "unauthorized"
		}
		if resp.StatusCode == http.StatusNotFound {
			kind = "not_found"
		}
		return nil, &APIError{Endpoint: path, StatusCode: resp.StatusCode, Kind: kind, Message: strings.TrimSpace(string(data))}
	}
	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, &APIError{Endpoint: path, StatusCode: resp.StatusCode, Kind: "invalid_response", Err: err}
	}
	if env.Success != nil && !*env.Success {
		kind := "rejected"
		if strings.Contains(strings.ToLower(env.Msg), "not found") {
			kind = "not_found"
		}
		return nil, &APIError{Endpoint: path, StatusCode: resp.StatusCode, Kind: kind, Message: env.Msg}
	}
	if len(env.Obj) == 0 {
		return json.RawMessage("null"), nil
	}
	return env.Obj, nil
}

func emailPath(email, suffix string) (string, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return "", errors.New("client ID (email) is required")
	}
	return "clients/" + suffix + "/" + url.PathEscape(email), nil
}

func (c *Client) getRecord(ctx context.Context, email string) (map[string]any, error) {
	path, err := emailPath(email, "get")
	if err != nil {
		return nil, err
	}
	raw, err := c.request(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return nil, err
	}
	if string(raw) == "null" || len(raw) == 0 {
		return nil, ErrNotFound
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, &APIError{Endpoint: path, Kind: "invalid_response", Err: err}
	}
	if nested, ok := obj["client"].(map[string]any); ok {
		for k, v := range obj {
			if k != "client" {
				nested[k] = v
			}
		}
		obj = nested
	}
	if emailValue, _ := obj["email"].(string); emailValue == "" {
		return nil, &APIError{Endpoint: path, Kind: "invalid_response", Message: "client object has no email"}
	}
	return obj, nil
}

func (c *Client) getTraffic(ctx context.Context, email string) (map[string]any, error) {
	path, err := emailPath(email, "traffic")
	if err != nil {
		return nil, err
	}
	raw, err := c.request(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return nil, err
	}
	var traffic map[string]any
	if string(raw) == "null" {
		return map[string]any{}, nil
	}
	if err := json.Unmarshal(raw, &traffic); err != nil {
		return nil, &APIError{Endpoint: path, Kind: "invalid_response", Err: err}
	}
	return traffic, nil
}

func (c *Client) CreateClient(ctx context.Context, req panel.CreateRequest) (panel.Client, error) {
	email := strings.TrimSpace(req.Name)
	if email == "" {
		return panel.Client{}, errors.New("client name/email is required")
	}
	if _, err := c.getRecord(ctx, email); err == nil {
		return panel.Client{}, fmt.Errorf("3x-ui client %q already exists", email)
	} else if !errors.Is(err, ErrNotFound) {
		return panel.Client{}, err
	}
	expiry := int64(0)
	if !req.ExpiresAt.IsZero() {
		expiry = req.ExpiresAt.UnixMilli()
	}
	payload := map[string]any{"client": map[string]any{"email": email, "expiryTime": expiry, "enable": true}, "inboundIds": []int64{c.inboundID}}
	_, mutationErr := c.request(ctx, http.MethodPost, "clients/add", payload, nil)
	record, verifyErr := c.getRecord(ctx, email)
	if verifyErr != nil {
		if mutationErr != nil {
			return panel.Client{}, fmt.Errorf("create client: %w (verification: %v)", mutationErr, verifyErr)
		}
		return panel.Client{}, fmt.Errorf("client creation was accepted but could not be verified: %w", verifyErr)
	}
	_ = record // existence is the authoritative postcondition for creation.
	// A failed POST may have committed before the connection was lost; the GET above is authoritative.
	link, err := c.clientLink(ctx, email)
	if err != nil {
		return panel.Client{}, fmt.Errorf("client %q was created, but its connection link could not be read: %w", email, err)
	}
	return panel.Client{ID: email, Link: link}, nil
}

func (c *Client) clientLink(ctx context.Context, email string) (string, error) {
	path, err := emailPath(email, "links")
	if err != nil {
		return "", err
	}
	raw, err := c.request(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return "", err
	}
	var links []string
	if err := json.Unmarshal(raw, &links); err != nil {
		return "", &APIError{Endpoint: path, Kind: "invalid_response", Err: err}
	}
	for _, link := range links {
		if strings.TrimSpace(link) != "" {
			return link, nil
		}
	}
	return "", errors.New("panel returned no connection links for this client")
}

func (c *Client) GetClient(ctx context.Context, id string) (panel.ClientInfo, error) {
	record, err := c.getRecord(ctx, id)
	if err != nil {
		return panel.ClientInfo{}, err
	}
	traffic, err := c.getTraffic(ctx, id)
	if err != nil {
		return panel.ClientInfo{}, err
	}
	info := panel.ClientInfo{
		Enabled:    boolValue(record["enable"]),
		ExpiresAt:  timeFromMillis(numberValue(record["expiryTime"])),
		Upload:     int64(numberValue(traffic["up"])),
		Download:   int64(numberValue(traffic["down"])),
		LastOnline: timeFromMillis(numberValue(traffic["lastOnline"])),
	}
	onlinePath := "clients/onlines"
	onlineRaw, onlineErr := c.request(ctx, http.MethodPost, onlinePath, nil, nil)
	if onlineErr == nil {
		var emails []string
		if err := json.Unmarshal(onlineRaw, &emails); err != nil {
			return panel.ClientInfo{}, &APIError{Endpoint: onlinePath, Kind: "invalid_response", Err: err}
		}
		for _, email := range emails {
			if strings.EqualFold(email, id) {
				info.Online = true
				break
			}
		}
	} else if !isUnsupported(onlineErr) {
		return panel.ClientInfo{}, onlineErr
	}
	hwidPath, _ := emailPath(id, "hwids")
	hwidRaw, hwidErr := c.request(ctx, http.MethodPost, hwidPath, nil, nil)
	if hwidErr == nil {
		var devices []map[string]any
		if err := json.Unmarshal(hwidRaw, &devices); err != nil {
			return panel.ClientInfo{}, &APIError{Endpoint: hwidPath, Kind: "invalid_response", Err: err}
		}
		info.Devices = make([]panel.DeviceInfo, 0, len(devices))
		for _, d := range devices {
			info.Devices = append(info.Devices, panel.DeviceInfo{Fingerprint: stringValue(d["fingerprint"]), UserAgent: stringValue(d["userAgent"]), OS: stringValue(d["deviceOs"]), Model: stringValue(d["deviceModel"]), LastSeen: timeFromMillis(numberValue(d["lastSeen"]))})
		}
	} else if !isUnsupported(hwidErr) {
		return panel.ClientInfo{}, hwidErr
	}
	return info, nil
}

func isUnsupported(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

func (c *Client) SetExpiry(ctx context.Context, id string, expiresAt time.Time) error {
	if _, err := c.getRecord(ctx, id); err != nil {
		return err
	}
	path, err := emailPath(id, "update")
	if err != nil {
		return err
	}
	expected := expiresAt.UnixMilli()
	if expiresAt.IsZero() {
		expected = 0
	}
	_, mutationErr := c.request(ctx, http.MethodPost, path, map[string]any{"expiryTime": expected}, nil)
	record, verifyErr := c.getRecord(ctx, id)
	if verifyErr != nil {
		if mutationErr != nil {
			return fmt.Errorf("update expiry: %w (verification: %v)", mutationErr, verifyErr)
		}
		return verifyErr
	}
	actual := int64(numberValue(record["expiryTime"]))
	if actual != expected {
		if mutationErr != nil {
			return mutationErr
		}
		return fmt.Errorf("expiry verification failed: panel has %d, expected %d", actual, expected)
	}
	return nil
}

func (c *Client) DeleteClient(ctx context.Context, id string) error {
	if _, err := c.getRecord(ctx, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	path, err := emailPath(id, "del")
	if err != nil {
		return err
	}
	_, mutationErr := c.request(ctx, http.MethodPost, path, nil, nil)
	_, verifyErr := c.getRecord(ctx, id)
	if errors.Is(verifyErr, ErrNotFound) {
		return nil
	}
	if verifyErr != nil {
		if mutationErr != nil {
			return fmt.Errorf("delete client: %w (verification: %v)", mutationErr, verifyErr)
		}
		return verifyErr
	}
	if mutationErr != nil {
		return mutationErr
	}
	return fmt.Errorf("delete verification failed: client %q still exists", id)
}

func (c *Client) Status(ctx context.Context) (panel.Status, error) {
	raw, err := c.request(ctx, http.MethodGet, "server/status", nil, nil)
	if err != nil {
		return panel.Status{}, err
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return panel.Status{}, &APIError{Endpoint: "server/status", Kind: "invalid_response", Err: err}
	}
	status := panel.Status{PanelVersion: stringValue(obj["panelVersion"]), Uptime: time.Duration(numberValue(obj["uptime"])) * time.Second}
	if xray, ok := obj["xray"].(map[string]any); ok {
		status.XrayState = firstString(xray, "state", "status")
	}
	if status.XrayState == "" {
		status.XrayState = stringValue(obj["xrayState"])
	}
	if netTraffic, ok := obj["netTraffic"].(map[string]any); ok {
		status.Upload = int64(firstNumber(netTraffic, "sent", "upload", "up"))
		status.Download = int64(firstNumber(netTraffic, "recv", "download", "down"))
	}
	return status, nil
}

func (c *Client) Logs(ctx context.Context, count int) ([]string, error) {
	if count < 0 {
		return nil, errors.New("log count cannot be negative")
	}
	if count > 10000 {
		return nil, errors.New("log count cannot exceed 10000")
	}
	path := "server/logs/" + strconv.Itoa(count)
	raw, err := c.request(ctx, http.MethodPost, path, nil, url.Values{})
	if err != nil {
		return nil, err
	}
	var lines []string
	if err := json.Unmarshal(raw, &lines); err != nil {
		return nil, &APIError{Endpoint: path, Kind: "invalid_response", Err: err}
	}
	return lines, nil
}

func boolValue(v any) bool     { b, _ := v.(bool); return b }
func stringValue(v any) string { s, _ := v.(string); return s }
func numberValue(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case json.Number:
		f, _ := n.Float64()
		return f
	case int64:
		return float64(n)
	case int:
		return float64(n)
	default:
		return 0
	}
}
func firstNumber(m map[string]any, keys ...string) float64 {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			return numberValue(v)
		}
	}
	return 0
}
func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s := stringValue(m[k]); s != "" {
			return s
		}
	}
	return ""
}
func timeFromMillis(ms float64) time.Time {
	if ms <= 0 || ms > math.MaxInt64 {
		return time.Time{}
	}
	return time.UnixMilli(int64(ms))
}

var _ panel.Panel = (*Client)(nil)
