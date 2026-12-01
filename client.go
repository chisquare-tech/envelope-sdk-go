// Package envelope is the Go SDK for the Envelope API (https://envelope.mx/docs/api).
//
//	c := envelope.New(os.Getenv("ENVELOPE_API_KEY"))
//	res, err := c.Messages.Send(ctx, &envelope.MessagesSendRequest{
//		From: "hello@yourdomain.com", To: []string{"ada@example.com"},
//		Subject: "Hello", Text: "Sent with Envelope.",
//	}, nil)
//
// The operations are generated from the API's OpenAPI document
// (zz_generated.go); this file is the transport they share.
package envelope

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Version is this SDK's version, sent in the User-Agent.
const Version = "0.1.0"

// Option configures a Client.
type Option func(*transport)

// WithBaseURL points the client at another address (a local test server).
func WithBaseURL(u string) Option { return func(t *transport) { t.base = strings.TrimRight(u, "/") } }

// WithHTTPClient replaces the HTTP client (timeouts, proxies, tests).
func WithHTTPClient(c *http.Client) Option { return func(t *transport) { t.http = c } }

// New returns a client that authenticates with apiKey (env_live_… or env_test_…).
func New(apiKey string, opts ...Option) *Client {
	t := &transport{key: apiKey, base: DefaultBaseURL, http: &http.Client{Timeout: 30 * time.Second}}
	for _, o := range opts {
		o(t)
	}
	return newServices(t)
}

// Error is what a failed request returns.
type Error struct {
	// Status is the HTTP status (0 when no answer came).
	Status int
	// Code is the API's stable error code ("not_found", "rate_limited"…), when it sent one.
	Code    string
	Message string
	// RetryAfter is set on 429 and 503.
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("envelope: %d %s: %s", e.Status, e.Code, e.Message)
	}
	return fmt.Sprintf("envelope: %d: %s", e.Status, e.Message)
}

// Page is one page of a list; pass NextCursor back as the Cursor parameter
// for the next. NextCursor is empty on the last page.
type Page[T any] struct {
	Data       []T
	NextCursor string
}

type pageMeta struct {
	NextCursor string `json:"nextCursor"`
}

type transport struct {
	key  string
	base string
	http *http.Client
}

func (t *transport) do(ctx context.Context, method, path string, q url.Values, h map[string]string, body any, binary bool, out any, meta *pageMeta) error {
	u := t.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var rd io.Reader
	ctype := ""
	if body != nil {
		if binary {
			rd, ctype = bytes.NewReader(body.([]byte)), "application/octet-stream"
		} else {
			b, err := json.Marshal(body)
			if err != nil {
				return err
			}
			rd, ctype = bytes.NewReader(b), "application/json"
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+t.key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "envelope-sdk-go/"+Version)
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	for k, v := range h {
		req.Header.Set(k, v)
	}
	res, err := t.http.Do(req)
	if err != nil {
		return &Error{Message: err.Error()}
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return &Error{Status: res.StatusCode, Message: err.Error()}
	}
	var env struct {
		Data    json.RawMessage `json:"data"`
		Meta    *pageMeta       `json:"meta"`
		Message string          `json:"message"`
		Code    string          `json:"code"`
	}
	_ = json.Unmarshal(raw, &env)
	if res.StatusCode >= 300 {
		e := &Error{Status: res.StatusCode, Code: env.Code, Message: env.Message}
		if e.Code == "" {
			var d struct {
				Code string `json:"code"`
			}
			_ = json.Unmarshal(env.Data, &d)
			e.Code = d.Code
		}
		if e.Message == "" {
			e.Message = http.StatusText(res.StatusCode)
		}
		if s, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil {
			e.RetryAfter = time.Duration(s) * time.Second
		}
		return e
	}
	if meta != nil && env.Meta != nil {
		*meta = *env.Meta
	}
	if out == nil || len(env.Data) == 0 || string(env.Data) == "null" {
		return nil
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return fmt.Errorf("envelope: decoding the answer: %w", err)
	}
	return nil
}

// setQuery adds a parameter unless it is the zero value.
func setQuery(q url.Values, name string, v any) {
	switch x := v.(type) {
	case []string:
		for _, s := range x {
			q.Add(name, s)
		}
	default:
		if s := str(v); s != "" {
			q.Set(name, s)
		}
	}
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case *string:
		if x != nil {
			return *x
		}
	case *int64:
		if x != nil {
			return strconv.FormatInt(*x, 10)
		}
	case int64:
		if x != 0 {
			return strconv.FormatInt(x, 10)
		}
	case *bool:
		if x != nil {
			return strconv.FormatBool(*x)
		}
	case *float64:
		if x != nil {
			return strconv.FormatFloat(*x, 'f', -1, 64)
		}
	}
	return ""
}

// Int64 and Bool make the pointers optional request fields take.
func Int64(v int64) *int64 { return &v }

// Bool returns a pointer to v.
func Bool(v bool) *bool { return &v }

// ErrSignature is returned by VerifyWebhook for a delivery that is not from Envelope.
var ErrSignature = errors.New("envelope: webhook signature does not match")
