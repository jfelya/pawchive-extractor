package main

import (
	"errors"
	"strings"
	"testing"
)

func TestRedactHidesTheToken(t *testing.T) {
	token := "123:ABC"
	err := errors.New(`Post "https://api.telegram.org/bot` + token + `/getMe": dial tcp: timeout`)
	got := redact(err, token).Error()
	if strings.Contains(got, token) {
		t.Fatalf("token leaked: %s", got)
	}
	if !strings.Contains(got, "[token]") {
		t.Fatalf("redaction missing: %s", got)
	}
	if redact(nil, token) != nil {
		t.Fatal("nil error must stay nil")
	}
}
