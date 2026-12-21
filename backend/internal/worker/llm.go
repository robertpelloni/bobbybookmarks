package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"time"
)

// intakeLLMURL mirrors LMSTUDIO_URL in _research_worker_v3.py. It is a
// variable so hermetic tests can point it at an httptest server instead of
// a live LM Studio instance.
var intakeLLMURL = "http://localhost:1234/v1/chat/completions"

// intakeLLMCooldown mirrors the time.sleep(2) "let GPU cool" pause between
// model switches in Python call_llm. It is a variable so tests run without
// the delay. It applies between attempts only, not after the final one.
var intakeLLMCooldown = 2 * time.Second

// intakeLLMModel mirrors one (model, timeout) entry of MODELS_FAST /
// MODELS_QUALITY in _research_worker_v3.py.
type intakeLLMModel struct {
	name       string
	timeoutSec int
}

// intakeFastModels mirrors MODELS_FAST; intakeQualityModels mirrors
// MODELS_QUALITY. Order is the fallback order.
var intakeFastModels = []intakeLLMModel{
	{"liquid/lfm2.5-1.2b", 60},
	{"gemma-4-e2b-uncensored-hauhaucs-aggressive", 90},
}

var intakeQualityModels = []intakeLLMModel{
	{"gemma-4-e2b-uncensored-hauhaucs-aggressive", 90},
	{"gemma-4-e4b-uncensored-hauhaucs-aggressive", 120},
	{"liquid/lfm2.5-1.2b", 60},
}

// intakeChatRequest mirrors the LM Studio chat-completions body Python
// call_llm posts: model + single user message, temperature 0.2, 400
// max tokens.
type intakeChatRequest struct {
	Model       string          `json:"model"`
	Messages    []intakeChatMsg `json:"messages"`
	Temperature float64         `json:"temperature"`
	MaxTokens   int             `json:"max_tokens"`
}

type intakeChatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// intakeChatResponse carries only the fields callIntakeLLM reads:
// choices[0].message.content.
type intakeChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// callIntakeLLM is a port of Python call_llm (_research_worker_v3.py:137):
// try each model in the fast (or quality, when preferBig) table with its
// own timeout; the first response whose content exceeds 30 runes wins and
// is returned with its model name. Non-200 status, short/empty content,
// bad payloads, and transport errors all fall through to the next model.
// It reports ("", "", false) when every model fails, mirroring Python's
// (None, None). Each attempt bumps LLMCalls and a total failure bumps
// LLMFailures, mirroring the Python stats counters. It performs no queue
// writes; it runs only inside runNativeIntake via nativeCallIntakeLLM, so
// no default-path behavior changes.
func callIntakeLLM(prompt string, preferBig bool) (string, string, bool) {
	models := intakeFastModels
	if preferBig {
		models = intakeQualityModels
	}
	for i, m := range models {
		noteNativeLLMCall()
		if text, ok := postIntakePrompt(m, prompt); ok {
			return text, m.name, true
		}
		if i < len(models)-1 && intakeLLMCooldown > 0 {
			time.Sleep(intakeLLMCooldown)
		}
	}
	noteNativeLLMFailure()
	return "", "", false
}

// postIntakePrompt posts one prompt to one model and reports whether its
// content cleared the >30-rune acceptance bar.
func postIntakePrompt(m intakeLLMModel, prompt string) (string, bool) {
	body, err := json.Marshal(intakeChatRequest{
		Model:       m.name,
		Messages:    []intakeChatMsg{{Role: "user", Content: prompt}},
		Temperature: 0.2,
		MaxTokens:   400,
	})
	if err != nil {
		return "", false
	}
	client := &http.Client{Timeout: time.Duration(m.timeoutSec) * time.Second}
	resp, err := client.Post(intakeLLMURL, "application/json", bytes.NewReader(body))
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", false
	}
	var data intakeChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", false
	}
	if len(data.Choices) == 0 {
		return "", false
	}
	text := data.Choices[0].Message.Content
	if len([]rune(text)) <= 30 {
		return "", false
	}
	return text, true
}
