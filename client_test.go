package envelope

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestSendUnwrapsDataAndSendsTheKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/messages" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer env_test_x" || r.Header.Get("Idempotency-Key") != "k1" {
			t.Errorf("request: %s %s %v", r.Method, r.URL.Path, r.Header)
		}
		var body map[string]any
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		if body["subject"] != "Hi" || body["text"] != "x" || body["html"] != nil {
			t.Errorf("body: %s", b)
		}
		w.WriteHeader(202)
		w.Write([]byte(`{"success":true,"data":{"id":"msg_1","status":"queued","recipients":["a@b.test"]}}`))
	}))
	defer srv.Close()
	c := New("env_test_x", WithBaseURL(srv.URL))
	res, err := c.Messages.Send(context.Background(), &MessagesSendRequest{From: "x@y.test", To: []string{"a@b.test"}, Subject: "Hi", Text: "x"}, &MessagesSendParams{IdempotencyKey: "k1"})
	if err != nil || res.ID != "msg_1" || res.Status != "queued" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestListsArePagedAndErrorsCarryTheCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/inboxes":
			if r.URL.Query().Get("cursor") != "c1" || r.URL.Query().Get("limit") != "2" {
				t.Errorf("query: %s", r.URL.RawQuery)
			}
			w.Write([]byte(`{"data":[{"id":"in_1"},{"id":"in_2"}],"meta":{"nextCursor":"c2"}}`))
		default:
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(429)
			w.Write([]byte(`{"success":false,"message":"slow down","data":{"code":"rate_limited"}}`))
		}
	}))
	defer srv.Close()
	c := New("k", WithBaseURL(srv.URL))
	p, err := c.Inboxes.List(context.Background(), &InboxesListParams{Cursor: "c1", Limit: Int64(2)})
	if err != nil || len(p.Data) != 2 || p.Data[1].ID != "in_2" || p.NextCursor != "c2" {
		t.Fatalf("%+v %v", p, err)
	}
	_, err = c.Messages.Get(context.Background(), "m1")
	var e *Error
	if !errors.As(err, &e) || e.Status != 429 || e.Code != "rate_limited" || e.Message != "slow down" || e.RetryAfter != 7*time.Second {
		t.Fatalf("%#v", err)
	}
}

func sign(secret string, ts int64, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatInt(ts, 10) + "."))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

func TestVerifyWebhook(t *testing.T) {
	body := []byte(`{"id":"ev_1","type":"message.delivered","project_id":"p1","resource":{"type":"message","id":"m1"},"data":{}}`)
	now := time.Now().Unix()
	good := "t=" + strconv.FormatInt(now, 10) + ",v1=" + sign("whsec_a", now, body)
	ev, err := VerifyWebhook(body, good, "whsec_a", 0)
	if err != nil || ev.Type != "message.delivered" || ev.Resource.ID != "m1" {
		t.Fatalf("%+v %v", ev, err)
	}
	// While a secret rotates, either signature passes.
	both := "t=" + strconv.FormatInt(now, 10) + ",v1=" + sign("whsec_old", now, body) + ",v1=" + sign("whsec_a", now, body)
	if _, err := VerifyWebhook(body, both, "whsec_a", 0); err != nil {
		t.Fatal(err)
	}
	for name, h := range map[string]string{
		"wrong secret": "t=" + strconv.FormatInt(now, 10) + ",v1=" + sign("whsec_b", now, body),
		"replayed":     "t=" + strconv.FormatInt(now-600, 10) + ",v1=" + sign("whsec_a", now-600, body),
		"no signature": "t=" + strconv.FormatInt(now, 10),
		"garbage":      "nonsense",
	} {
		if _, err := VerifyWebhook(body, h, "whsec_a", 0); !errors.Is(err, ErrSignature) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := VerifyWebhook(append(body, ' '), good, "whsec_a", 0); !errors.Is(err, ErrSignature) {
		t.Error("a changed body passed")
	}
}
