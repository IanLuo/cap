package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConfigFromPrefersCapKeyAndDefaultsToGrok(t *testing.T) {
	cfg, ok := ConfigFrom([]string{"XAI_API_KEY=from-xai", "CAP_API_KEY=from-cap"}, "")
	if !ok || cfg.APIKey != "from-cap" || cfg.Model != DefaultModel || cfg.BaseURL != DefaultBase {
		t.Fatalf("cfg = %+v ok %v", cfg, ok)
	}
	cfg, ok = ConfigFrom([]string{"XAI_API_KEY=from-xai", "CAP_MODEL=grok-4", "CAP_API_BASE=http://127.0.0.1:9/v1/"}, "named")
	if !ok || cfg.APIKey != "from-xai" || cfg.Model != "named" || cfg.BaseURL != "http://127.0.0.1:9/v1" {
		t.Fatalf("override cfg = %+v", cfg)
	}
}

func TestConfigFromWithoutAKeyIsRetrieval(t *testing.T) {
	if _, ok := ConfigFrom([]string{"CAP_MODEL=grok-4.7"}, ""); ok {
		t.Fatal("a model name without a key should not build a client")
	}
	if _, ok := ConfigFrom(nil, ""); ok {
		t.Fatal("empty env should not build a client")
	}
}

func TestNewRefusesABadBase(t *testing.T) {
	if _, err := New(Config{BaseURL: "not a url", APIKey: "k", Model: "m"}, nil); err == nil {
		t.Fatal("accepted a base that is not an http URL")
	}
	if _, err := New(Config{BaseURL: DefaultBase, APIKey: "  ", Model: "m"}, nil); err == nil {
		t.Fatal("accepted an empty key")
	}
}

func TestClientSendsOpenAIChatCompletion(t *testing.T) {
	const key = "test-key"
	var gotAuth, gotPath, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"content":" It is in 1Password. "}}]}`)
	}))
	defer srv.Close()

	c, err := New(Config{BaseURL: srv.URL, APIKey: key, Model: "grok-4.7"}, nil)
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	got, err := c.Complete(context.Background(), []Message{{Role: "user", Content: "where is the key?"}})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if got != "It is in 1Password." {
		t.Fatalf("reply = %q", got)
	}
	if gotAuth != "Bearer "+key {
		t.Fatalf("authorization = %q", gotAuth)
	}
	if gotPath != "/chat/completions" {
		t.Fatalf("path = %q", gotPath)
	}
	var req chatRequest
	if err := json.Unmarshal([]byte(gotBody), &req); err != nil {
		t.Fatalf("body: %v\n%s", err, gotBody)
	}
	if req.Model != "grok-4.7" || req.Stream || len(req.Messages) != 1 || req.Messages[0].Content != "where is the key?" {
		t.Fatalf("request = %+v", req)
	}
	if strings.Contains(gotBody, key) {
		t.Fatal("the key was in the request body")
	}
}

func TestClientOmitsTheKeyFromErrors(t *testing.T) {
	const key = "super-secret-key"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad "+key, http.StatusUnauthorized)
	}))
	defer srv.Close()

	c, err := New(Config{BaseURL: srv.URL, APIKey: key, Model: "grok-4.7"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Complete(context.Background(), []Message{{Role: "user", Content: "hi"}})
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Fatalf("error = %v, want the status", err)
	}
	if strings.Contains(err.Error(), key) {
		t.Fatalf("error echoes the key: %v", err)
	}
}

func TestClientRefusesARedirect(t *testing.T) {
	const key = "super-secret-key"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	defer srv.Close()

	c, err := New(Config{BaseURL: srv.URL, APIKey: key, Model: "grok-4.7"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Complete(context.Background(), []Message{{Role: "user", Content: "hi"}})
	if err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("error = %v, want a refused redirect", err)
	}
	if strings.Contains(err.Error(), key) {
		t.Fatalf("error echoes the key: %v", err)
	}
}

func TestClientRejectsAnEmptyCompletion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":"  "}}]}`)
	}))
	defer srv.Close()
	c, err := New(Config{BaseURL: srv.URL, APIKey: "k", Model: "m"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Complete(context.Background(), []Message{{Role: "user", Content: "hi"}}); err == nil {
		t.Fatal("accepted an empty completion")
	}
}
