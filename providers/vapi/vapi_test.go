package vapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Speechify-AI/tts-shims/internal/config"
	"github.com/Speechify-AI/tts-shims/internal/shim"
)

func TestTranslateVoiceRequest(t *testing.T) {
	body := `{"message":{"type":"voice-request","text":"Hello from Vapi","sampleRate":24000,"timestamp":1720000000000,"call":{},"assistant":{}}}`
	req := httptest.NewRequest("POST", "/synthesize", strings.NewReader(body))

	tr, err := (&Provider{}).Translate(req, shim.Defaults{Model: "simba-english"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tr.Backend != shim.BackendStream {
		t.Fatalf("backend = %v, want stream", tr.Backend)
	}
	if tr.EmptyAudio {
		t.Error("EmptyAudio = true, want false for non-empty text")
	}
	if tr.Request.Input != "Hello from Vapi" {
		t.Errorf("input = %q", tr.Request.Input)
	}
	if tr.Request.VoiceID != "geffen_32" {
		t.Errorf("voice_id = %q, want geffen_32", tr.Request.VoiceID)
	}
	if tr.Request.Model != "simba-3.2" {
		t.Errorf("model = %q, want simba-3.2", tr.Request.Model)
	}
	if tr.Request.OutputFormat != "pcm_24000" {
		t.Errorf("output_format = %q, want pcm_24000", tr.Request.OutputFormat)
	}
	if tr.Format.ContentType != "application/octet-stream" {
		t.Errorf("content-type = %q, want application/octet-stream", tr.Format.ContentType)
	}
}

func TestTranslateAllowsEmptyOrWhitespaceText(t *testing.T) {
	for name, text := range map[string]string{
		"empty":      ``,
		"whitespace": ` \t\n `,
	} {
		t.Run(name, func(t *testing.T) {
			body := `{"message":{"type":"voice-request","text":"` + text + `","sampleRate":24000}}`
			req := httptest.NewRequest("POST", "/synthesize", strings.NewReader(body))

			tr, err := (&Provider{}).Translate(req, shim.Defaults{Model: "simba-english"})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tr.Request.Input != "" {
				t.Errorf("input = %q, want empty", tr.Request.Input)
			}
			if !tr.EmptyAudio {
				t.Error("EmptyAudio = false, want true")
			}
		})
	}
}

func TestHandlerReturnsEmptyAudioForWhitespaceText(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("upstream must not be called for whitespace-only text")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer upstream.Close()

	h := shim.NewHandler(New(), config.Config{UpstreamBaseURL: upstream.URL, RequestTimeout: 5 * time.Second})
	body := `{"message":{"type":"voice-request","text":"   ","sampleRate":24000}}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/synthesize", strings.NewReader(body)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Errorf("content-type = %q, want application/octet-stream", ct)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body length = %d, want 0", rec.Body.Len())
	}
}

func TestTranslateHonorsConfiguredModel(t *testing.T) {
	req := httptest.NewRequest("POST", "/synthesize", strings.NewReader(`{"message":{"type":"voice-request","text":"hi","sampleRate":16000}}`))

	tr, err := (&Provider{}).Translate(req, shim.Defaults{Model: "custom-model"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tr.Request.Model != "custom-model" {
		t.Errorf("model = %q, want custom-model", tr.Request.Model)
	}
	if tr.Request.OutputFormat != "pcm_16000" {
		t.Errorf("output_format = %q, want pcm_16000", tr.Request.OutputFormat)
	}
}

func TestTranslateRejectsWrongMessageType(t *testing.T) {
	req := httptest.NewRequest("POST", "/synthesize", strings.NewReader(`{"message":{"type":"status-update","text":"hi","sampleRate":24000}}`))

	_, err := (&Provider{}).Translate(req, shim.Defaults{Model: "simba-english"})
	if err == nil || !strings.Contains(err.Error(), "message.type") {
		t.Fatalf("err = %v, want message.type error", err)
	}
}

func TestTranslateRejectsUnsupportedSampleRate(t *testing.T) {
	req := httptest.NewRequest("POST", "/synthesize", strings.NewReader(`{"message":{"type":"voice-request","text":"hi","sampleRate":44100}}`))

	_, err := (&Provider{}).Translate(req, shim.Defaults{Model: "simba-english"})
	if err == nil || !strings.Contains(err.Error(), "sampleRate") {
		t.Fatalf("err = %v, want sampleRate error", err)
	}
}

func TestTranslateValidatesConfiguredSecret(t *testing.T) {
	t.Setenv("VAPI_SECRET", "expected-secret")
	req := httptest.NewRequest("POST", "/synthesize", strings.NewReader(`{"message":{"type":"voice-request","text":"hi","sampleRate":24000}}`))
	req.Header.Set("X-VAPI-SECRET", "expected-secret")

	if _, err := (&Provider{}).Translate(req, shim.Defaults{Model: "simba-english"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestTranslateRejectsInvalidConfiguredSecret(t *testing.T) {
	t.Setenv("VAPI_SECRET", "expected-secret")
	req := httptest.NewRequest("POST", "/synthesize", strings.NewReader(`{"message":{"type":"voice-request","text":"hi","sampleRate":24000}}`))
	req.Header.Set("X-VAPI-SECRET", "wrong-secret")

	_, err := (&Provider{}).Translate(req, shim.Defaults{Model: "simba-english"})
	if err == nil || !strings.Contains(err.Error(), "X-VAPI-SECRET") {
		t.Fatalf("err = %v, want X-VAPI-SECRET error", err)
	}
}

func TestTranslateRejectsMissingConfiguredSecret(t *testing.T) {
	t.Setenv("SHIM_VAPI_SECRET", "expected-secret")
	req := httptest.NewRequest("POST", "/synthesize", strings.NewReader(`{"message":{"type":"voice-request","text":"hi","sampleRate":24000}}`))

	_, err := (&Provider{}).Translate(req, shim.Defaults{Model: "simba-english"})
	if err == nil || !strings.Contains(err.Error(), "X-VAPI-SECRET") {
		t.Fatalf("err = %v, want X-VAPI-SECRET error", err)
	}
}

func TestUpstreamAuthDoesNotPassThroughVapiCallerCredentials(t *testing.T) {
	req := httptest.NewRequest("POST", "/synthesize", nil)
	req.Header.Set("Authorization", "Bearer caller-token")

	if auth := (&Provider{}).UpstreamAuth(req, ""); auth.Bearer != "" {
		t.Fatalf("bearer = %q, want empty", auth.Bearer)
	}
}
