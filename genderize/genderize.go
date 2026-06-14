// Package genderize is the library behind the genderize command line:
// the HTTP client, request shaping, and the typed data models for the
// Genderize.io API (predict gender from a first name).
//
// The Client is the spine every command shares. It sets a real User-Agent,
// paces requests so a busy session stays polite, and retries the transient
// failures (429 and 5xx) that any public API throws under load.
package genderize

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Config holds all tuneable parameters for a Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Timeout   time.Duration
	Retries   int
}

// DefaultConfig returns the production configuration for api.genderize.io.
func DefaultConfig() Config {
	return Config{
		BaseURL:   "https://api.genderize.io",
		UserAgent: "genderize-cli/0.1.0 (github.com/tamnd/genderize-cli)",
		Rate:      0,
		Timeout:   30 * time.Second,
		Retries:   3,
	}
}

// Prediction is the gender-prediction result for one first name.
type Prediction struct {
	Name        string  `json:"name"`
	Gender      string  `json:"gender"`
	Probability float64 `json:"probability"`
	Count       int     `json:"count"`
	Country     string  `json:"country_id,omitempty"`
}

// Client talks to api.genderize.io over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client configured from cfg.
func NewClient(cfg Config) *Client {
	return &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
}

// Predict returns the gender prediction for a single first name.
// country is an ISO 3166-1 alpha-2 code (e.g. "US") or empty string for the
// global prediction.
func (c *Client) Predict(ctx context.Context, name, country string) (*Prediction, error) {
	params := url.Values{}
	params.Set("name", name)
	if country != "" {
		params.Set("country_id", country)
	}
	u := c.cfg.BaseURL + "?" + params.Encode()
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var p Prediction
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, fmt.Errorf("genderize: decode response: %w", err)
	}
	return &p, nil
}

// Batch returns gender predictions for up to 10 names.
// country is an ISO 3166-1 alpha-2 code or empty string for global predictions.
func (c *Client) Batch(ctx context.Context, names []string, country string) ([]Prediction, error) {
	if len(names) == 0 {
		return nil, nil
	}
	params := url.Values{}
	for _, name := range names {
		params.Add("name[]", name)
	}
	if country != "" {
		params.Set("country_id", country)
	}
	u := c.cfg.BaseURL + "?" + params.Encode()
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var ps []Prediction
	if err := json.Unmarshal(body, &ps); err != nil {
		return nil, fmt.Errorf("genderize: decode batch response: %w", err)
	}
	return ps, nil
}

func (c *Client) get(ctx context.Context, u string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, u)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("genderize: get %s: %w", u, lastErr)
}

func (c *Client) do(ctx context.Context, u string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
