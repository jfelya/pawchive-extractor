package bot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSendMessageAndGetUpdates(t *testing.T) {
	var lastPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastPath = r.URL.Path
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case strings.HasSuffix(lastPath, "/sendMessage"):
			if body["text"] != "hola" {
				t.Errorf("text = %v", body["text"])
			}
			w.Write([]byte(`{"ok":true,"result":{"message_id":77,"chat":{"id":1}}}`))
		case strings.HasSuffix(lastPath, "/getUpdates"):
			if body["offset"].(float64) != 5 {
				t.Errorf("offset = %v", body["offset"])
			}
			w.Write([]byte(`{"ok":true,"result":[{"update_id":6,"message":{"message_id":1,"chat":{"id":9},"from":{"id":9},"text":"hi"}}]}`))
		default:
			w.Write([]byte(`{"ok":true,"result":true}`))
		}
	}))
	defer srv.Close()

	c := NewClient("TOKEN")
	c.Base = srv.URL
	c.HTTP = srv.Client()

	id, err := c.SendMessage(context.Background(), 1, "hola", nil)
	if err != nil || id != 77 {
		t.Fatalf("send: id=%d err=%v", id, err)
	}
	if !strings.Contains(lastPath, "/botTOKEN/") {
		t.Fatalf("token missing from path: %s", lastPath)
	}

	ups, err := c.GetUpdates(context.Background(), 5, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(ups) != 1 || ups[0].Message.Text != "hi" || ups[0].Message.Chat.ID != 9 {
		t.Fatalf("updates = %+v", ups)
	}
}

func TestRateLimitIsRetried(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Write([]byte(`{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":0}}`))
			return
		}
		w.Write([]byte(`{"ok":true,"result":{"message_id":3,"chat":{"id":1}}}`))
	}))
	defer srv.Close()

	c := NewClient("T")
	c.Base = srv.URL
	c.HTTP = srv.Client()
	id, err := c.SendMessage(context.Background(), 1, "x", nil)
	if err != nil || id != 3 {
		t.Fatalf("id=%d err=%v", id, err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d", calls)
	}
}

func TestAPIErrorIsNotRetried(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Write([]byte(`{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`))
	}))
	defer srv.Close()

	c := NewClient("T")
	c.Base = srv.URL
	c.HTTP = srv.Client()
	_, err := c.SendMessage(context.Background(), 1, "x", nil)
	if err == nil || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}
