package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func TestBuiltinInitializationDoesNotContactProvider(t *testing.T) {
	var calls atomic.Int64
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
		calls.Add(1)
		return nil, fmt.Errorf("unexpected network dial during init")
	}
	previous := http.DefaultTransport
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = previous }()
	prefs := defaultPreferences()
	prefs.Models = []modelProfile{{APIKey: "test-only-not-a-real-key", BaseURL: "https://example.invalid/v1", Model: "test-model"}}
	prefs.DefaultModel = 0
	start := time.Now()
	conversation, closeConversation, err := builtinConversation(prefs, t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	if conversation == nil || closeConversation == nil {
		t.Fatal("missing initialized conversation resources")
	}
	closeConversation()
	if calls.Load() != 0 {
		t.Fatal("provider contacted during initialization")
	}
	t.Logf("local builtin initialization and cleanup: %s, provider network dials: %d", time.Since(start), calls.Load())
}
