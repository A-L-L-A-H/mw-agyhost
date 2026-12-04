package chat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type StreamChunk struct {
	Content string `json:"content"`
	Done    bool   `json:"done"`
	Error   error  `json:"-"`
}

type ProviderConfig struct {
	Name    string
	BaseURL string
	APIKey  string
	Model   string
	Timeout time.Duration
}

type Client struct {
	providers []ProviderConfig
	http      *http.Client
}

func NewClient(providers ...ProviderConfig) *Client {
	if len(providers) == 0 {
		providers = DefaultProviders()
	}
	return &Client{
		providers: providers,
		http:      &http.Client{Timeout: 30 * time.Second},
	}
}

func DefaultProviders() []ProviderConfig {
	return []ProviderConfig{
		{Name: "magpie", BaseURL: "http://127.0.0.1:3425/v1", Model: "group/never-stuck", Timeout: 30 * time.Second},
		{Name: "ollama", BaseURL: "http://127.0.0.1:11434/v1", Model: "llama3.2", Timeout: 20 * time.Second},
		{Name: "lmstudio", BaseURL: "http://127.0.0.1:1234/v1", Model: "local-model", Timeout: 20 * time.Second},
	}
}

func (c *Client) ChatStream(ctx context.Context, messages []Message) <-chan StreamChunk {
	out := make(chan StreamChunk, 16)
	go func() {
		defer close(out)
		var lastErr error
		for _, p := range c.providers {
			err := c.tryProvider(ctx, p, messages, out)
			if err == nil {
				return
			}
			lastErr = err
		}
		// Offline fallback
		out <- StreamChunk{
			Content: fmt.Sprintf("[Offline Mode] Unable to reach local AI providers (%v). I can still report host status and diagnostics.", lastErr),
			Done:    true,
		}
	}()
	return out
}

func (c *Client) tryProvider(ctx context.Context, p ProviderConfig, messages []Message, out chan<- StreamChunk) error {
	if !strings.HasPrefix(p.BaseURL, "http://127.0.0.1") && !strings.HasPrefix(p.BaseURL, "http://localhost") {
		return errors.New("non-loopback provider blocked")
	}

	reqBody := map[string]any{
		"model":    p.Model,
		"messages": messages,
		"stream":   true,
	}
	b, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if p.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.APIKey)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("provider %s returned %d", p.Name, resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			out <- StreamChunk{Done: true}
			return nil
		}
		var delta struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &delta); err != nil {
			continue
		}
		if len(delta.Choices) > 0 && delta.Choices[0].Delta.Content != "" {
			out <- StreamChunk{Content: delta.Choices[0].Delta.Content}
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	out <- StreamChunk{Done: true}
	return nil
}
