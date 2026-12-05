// Package llm phrases an answer. It speaks the OpenAI chat-completions shape,
// so any service that implements that shape can stand in for the default, which
// is xAI's Grok API. A missing key is not an error here: the caller answers
// from the store instead.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// DefaultBase is xAI's OpenAI-compatible API root. The client posts to
	// {base}/chat/completions.
	DefaultBase = "https://api.x.ai/v1"

	// DefaultModel is the Grok model used when neither the flag nor CAP_MODEL
	// names one.
	DefaultModel = "grok-4.7"
)

// Message is one chat turn. Role is system, user, or assistant.
type Message struct {
	Role    string
	Content string
}

// Completer produces one completion for the messages.
type Completer interface {
	Complete(ctx context.Context, messages []Message) (string, error)
}

// Config is one configured endpoint. The key is held in memory for the
// process and is never written to the store.
type Config struct {
	BaseURL string
	APIKey  string
	Model   string
}

// ConfigFrom reads the endpoint from the environment. The key is CAP_API_KEY,
// or XAI_API_KEY when that is unset. CAP_API_BASE overrides the default root
// and CAP_MODEL overrides the default model; modelOverride, when set, wins
// over CAP_MODEL. ok is false when no key is set, which is the retrieval-only
// path, not a failure.
func ConfigFrom(environ []string, modelOverride string) (Config, bool) {
	env := map[string]string{}
	for _, e := range environ {
		k, v, ok := strings.Cut(e, "=")
		if !ok {
			continue
		}
		env[k] = v
	}
	key := strings.TrimSpace(env["CAP_API_KEY"])
	if key == "" {
		key = strings.TrimSpace(env["XAI_API_KEY"])
	}
	if key == "" {
		return Config{}, false
	}
	base := strings.TrimSpace(env["CAP_API_BASE"])
	if base == "" {
		base = DefaultBase
	}
	model := strings.TrimSpace(modelOverride)
	if model == "" {
		model = strings.TrimSpace(env["CAP_MODEL"])
	}
	if model == "" {
		model = DefaultModel
	}
	return Config{BaseURL: strings.TrimRight(base, "/"), APIKey: key, Model: model}, true
}

// Client is an OpenAI-compatible chat client.
type Client struct {
	cfg  Config
	http *http.Client
}

// New checks cfg and returns a client. hc may be nil; a nil client gets a
// 30s timeout and refuses redirects, so the key stays on the host that was
// configured. A bad base URL is an error: the caller asked for a model and
// the configuration cannot reach one.
func New(cfg Config, hc *http.Client) (*Client, error) {
	if strings.TrimSpace(cfg.APIKey) == "" {
		return nil, errors.New("llm: no api key")
	}
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, fmt.Errorf("llm: api base must be an http(s) URL, got %q", cfg.BaseURL)
	}
	if strings.TrimSpace(cfg.Model) == "" {
		cfg.Model = DefaultModel
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if hc == nil {
		hc = &http.Client{
			Timeout: 30 * time.Second,
			// A redirect would carry the key to a host the user did not name.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return errors.New("llm: refusing redirect")
			},
		}
	}
	return &Client{cfg: cfg, http: hc}, nil
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content *string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Complete posts one non-streaming chat completion and returns the assistant
// text. The error names the status and a short slice of the body. It does not
// include the key; the key is sent only as the Authorization header.
func (c *Client) Complete(ctx context.Context, messages []Message) (string, error) {
	if len(messages) == 0 {
		return "", errors.New("llm: no messages")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	reqBody := chatRequest{Model: c.cfg.Model, Stream: false}
	for _, m := range messages {
		reqBody.Messages = append(reqBody.Messages, chatMessage{Role: m.Role, Content: m.Content})
	}
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("llm: encode: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("llm: request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	req.Header.Set("User-Agent", "cap")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("llm: %s", redact(err.Error(), c.cfg.APIKey))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("llm: read: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("llm: %s: %s", resp.Status, clip(redact(string(body), c.cfg.APIKey), 200))
	}
	var parsed chatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("llm: decode: %w", err)
	}
	if len(parsed.Choices) == 0 || parsed.Choices[0].Message.Content == nil {
		return "", errors.New("llm: empty completion")
	}
	text := strings.TrimSpace(*parsed.Choices[0].Message.Content)
	if text == "" {
		return "", errors.New("llm: empty completion")
	}
	return text, nil
}

// redact keeps a transport error from echoing the key back into a log line.
func redact(msg, key string) string {
	if key == "" {
		return msg
	}
	return strings.ReplaceAll(msg, key, "[redacted]")
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
