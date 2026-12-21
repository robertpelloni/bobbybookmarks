package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// stubIntakeServer returns a server that replies 200 with content built by
// fn from the requested model name, counting hits. A nil fn replies 500.
func stubIntakeServer(t *testing.T, hits *int, fn func(model string) (int, string)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits++
		var req intakeChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("could not decode intake request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Temperature != 0.2 || req.MaxTokens != 400 {
			t.Errorf("request params = temp %v max_tokens %d, want 0.2/400", req.Temperature, req.MaxTokens)
		}
		if len(req.Messages) != 1 || req.Messages[0].Role != "user" {
			t.Errorf("request messages = %+v, want one user message", req.Messages)
		}
		status, content := fn(req.Model)
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": content}}},
		})
	}))
}

// longContent pads the model name past the 30-rune acceptance bar.
func longContent(model string) string {
	return "enrichment response from model " + model + " with plenty of detail"
}

func withIntakeURL(t *testing.T, url string) {
	t.Helper()
	oldURL, oldCooldown := intakeLLMURL, intakeLLMCooldown
	intakeLLMURL = url
	intakeLLMCooldown = 0
	t.Cleanup(func() { intakeLLMURL, intakeLLMCooldown = oldURL, oldCooldown })
}

func TestCallIntakeLLMFastPath(t *testing.T) {
	var hits int
	srv := stubIntakeServer(t, &hits, func(model string) (int, string) {
		return http.StatusOK, longContent(model)
	})
	defer srv.Close()
	withIntakeURL(t, srv.URL)

	text, model, ok := callIntakeLLM("test prompt", false)
	if !ok {
		t.Fatal("callIntakeLLM = not ok, want ok on 200 with long content")
	}
	if model != intakeFastModels[0].name {
		t.Errorf("model = %q, want first fast model %q", model, intakeFastModels[0].name)
	}
	if !strings.Contains(text, model) {
		t.Errorf("text does not echo model %q: %.40q...", model, text)
	}
	if hits != 1 {
		t.Errorf("server hits = %d, want 1 (no fallback on success)", hits)
	}
}

func TestCallIntakeLLMFallsThrough(t *testing.T) {
	var hits int
	srv := stubIntakeServer(t, &hits, func(model string) (int, string) {
		if model == intakeFastModels[0].name {
			return http.StatusInternalServerError, ""
		}
		return http.StatusOK, longContent(model)
	})
	defer srv.Close()
	withIntakeURL(t, srv.URL)

	_, model, ok := callIntakeLLM("test prompt", false)
	if !ok {
		t.Fatal("callIntakeLLM = not ok, want fallback to second model")
	}
	if model != intakeFastModels[1].name {
		t.Errorf("model = %q, want second fast model %q", model, intakeFastModels[1].name)
	}
	if hits != 2 {
		t.Errorf("server hits = %d, want 2", hits)
	}
}

func TestCallIntakeLLMRejectsShortContent(t *testing.T) {
	var hits int
	srv := stubIntakeServer(t, &hits, func(model string) (int, string) {
		if model == intakeFastModels[0].name {
			return http.StatusOK, "too short"
		}
		return http.StatusOK, longContent(model)
	})
	defer srv.Close()
	withIntakeURL(t, srv.URL)

	_, model, ok := callIntakeLLM("test prompt", false)
	if !ok {
		t.Fatal("callIntakeLLM = not ok, want fallback past short content")
	}
	if model != intakeFastModels[1].name {
		t.Errorf("model = %q, want second fast model after short-content reject", model)
	}
}

func TestCallIntakeLLMAllFail(t *testing.T) {
	var hits int
	srv := stubIntakeServer(t, &hits, func(model string) (int, string) {
		return http.StatusBadGateway, ""
	})
	defer srv.Close()
	withIntakeURL(t, srv.URL)

	text, model, ok := callIntakeLLM("test prompt", false)
	if ok || text != "" || model != "" {
		t.Errorf("callIntakeLLM = (%q, %q, %v), want (\"\", \"\", false)", text, model, ok)
	}
	if hits != len(intakeFastModels) {
		t.Errorf("server hits = %d, want %d (every model tried)", hits, len(intakeFastModels))
	}
}

func TestCallIntakeLLMPreferBigUsesQualityTable(t *testing.T) {
	var hits int
	srv := stubIntakeServer(t, &hits, func(model string) (int, string) {
		return http.StatusOK, longContent(model)
	})
	defer srv.Close()
	withIntakeURL(t, srv.URL)

	_, model, ok := callIntakeLLM("test prompt", true)
	if !ok {
		t.Fatal("callIntakeLLM preferBig = not ok, want ok")
	}
	if model != intakeQualityModels[0].name {
		t.Errorf("model = %q, want first quality model %q", model, intakeQualityModels[0].name)
	}
}

func TestCallIntakeLLMUnreachable(t *testing.T) {
	withIntakeURL(t, "http://127.0.0.1:1/v1/chat/completions")
	old := intakeFastModels
	intakeFastModels = []intakeLLMModel{{"unreachable-model", 1}}
	defer func() { intakeFastModels = old }()

	start := time.Now()
	_, _, ok := callIntakeLLM("test prompt", false)
	if ok {
		t.Error("callIntakeLLM against refused port = ok, want false")
	}
	if elapsed := time.Since(start); elapsed > 30*time.Second {
		t.Errorf("unreachable call took %v, want fast transport failure", elapsed)
	}
}
