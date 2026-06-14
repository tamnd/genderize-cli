package genderize_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tamnd/genderize-cli/genderize"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *genderize.Client {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	cfg := genderize.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return genderize.NewClient(cfg)
}

func TestPredict_basic(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") != "Michael" {
			t.Errorf("expected name=Michael, got %q", r.URL.Query().Get("name"))
		}
		_, _ = w.Write([]byte(`{"count":2538090,"name":"Michael","gender":"male","probability":1.0}`))
	})
	p, err := c.Predict(context.Background(), "Michael", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Michael" {
		t.Errorf("Name = %q, want %q", p.Name, "Michael")
	}
	if p.Gender != "male" {
		t.Errorf("Gender = %q, want %q", p.Gender, "male")
	}
	if p.Probability != 1.0 {
		t.Errorf("Probability = %f, want 1.0", p.Probability)
	}
	if p.Count != 2538090 {
		t.Errorf("Count = %d, want 2538090", p.Count)
	}
}

func TestPredict_country(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("country_id") != "US" {
			t.Errorf("expected country_id=US, got %q", r.URL.Query().Get("country_id"))
		}
		_, _ = w.Write([]byte(`{"count":15000,"name":"Alex","gender":"male","probability":0.72,"country_id":"US"}`))
	})
	p, err := c.Predict(context.Background(), "Alex", "US")
	if err != nil {
		t.Fatal(err)
	}
	if p.Country != "US" {
		t.Errorf("Country = %q, want %q", p.Country, "US")
	}
	if p.Gender != "male" {
		t.Errorf("Gender = %q, want %q", p.Gender, "male")
	}
}

func TestBatch_multiple(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		names := r.Form["name[]"]
		if len(names) != 2 {
			t.Errorf("expected 2 names in batch, got %d: %v", len(names), names)
		}
		_, _ = w.Write([]byte(`[{"count":100000,"name":"alice","gender":"female","probability":0.98},{"count":80000,"name":"bob","gender":"male","probability":0.99}]`))
	})
	ps, err := c.Batch(context.Background(), []string{"alice", "bob"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 {
		t.Fatalf("got %d predictions, want 2", len(ps))
	}
	if ps[0].Name != "alice" || ps[0].Gender != "female" {
		t.Errorf("ps[0] = %+v, want {alice female ...}", ps[0])
	}
	if ps[1].Name != "bob" || ps[1].Gender != "male" {
		t.Errorf("ps[1] = %+v, want {bob male ...}", ps[1])
	}
}

func TestPredict_retry503(t *testing.T) {
	var hits int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"count":1000,"name":"retry","gender":"male","probability":0.8}`))
	}))
	defer ts.Close()

	cfg := genderize.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := genderize.NewClient(cfg)

	start := time.Now()
	p, err := c.Predict(context.Background(), "retry", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Gender != "male" {
		t.Errorf("Gender = %q, want male", p.Gender)
	}
	if hits != 3 {
		t.Errorf("server hits = %d, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestPredict_http404(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	_, err := c.Predict(context.Background(), "nobody", "")
	if err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestPredict_userAgent(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent header")
		}
		_, _ = w.Write([]byte(`{"count":1,"name":"test","gender":"female","probability":0.9}`))
	})
	_, err := c.Predict(context.Background(), "test", "")
	if err != nil {
		t.Fatal(err)
	}
}

func TestBatch_empty(t *testing.T) {
	called := false
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		_, _ = w.Write([]byte(`[]`))
	})
	ps, err := c.Batch(context.Background(), []string{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 0 {
		t.Errorf("expected 0 predictions, got %d", len(ps))
	}
	if called {
		t.Error("expected no network call for empty batch")
	}
}
