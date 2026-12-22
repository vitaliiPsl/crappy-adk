package chatgpt_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/providers"
	"github.com/vitaliiPsl/crappy-adk/providers/chatgpt"
)

func TestChatGPTRequiresExplicitCredentials(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "unrelated")

	if _, err := chatgpt.New("model"); err == nil {
		t.Fatal("accepted implicit API credentials")
	}
}

func TestChatGPTDoesNotRetryExhaustedQuota(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = fmt.Fprint(w, `{"error":{"code":"subscription_sharing_usage_limit_exceeded","message":"usage limit reached"}}`)
	}))
	t.Cleanup(server.Close)

	model, err := chatgpt.New("test", providers.WithBaseURL(server.URL), providers.WithCredentials(providers.Static(http.Header{"Authorization": {"Bearer test"}})))
	if err != nil {
		t.Fatal(err)
	}

	_, err = model.Generate(t.Context(), kit.ModelRequest{})
	if !errors.Is(err, kit.ErrQuotaExceeded) || attempts.Load() != 1 {
		t.Fatalf("err = %v, attempts = %d", err, attempts.Load())
	}
}

func TestChatGPTUsageErrors(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		event string
		want  error
	}{
		{`{"type":"response.failed","response":{"status":"failed","error":{"code":"subscription_sharing_usage_limit_exceeded"}}}`, kit.ErrQuotaExceeded},
		{`{"type":"response.failed","response":{"status":"failed","error":{"code":"subscription_sharing_usage_unavailable"}}}`, kit.ErrServerError},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "data: %s\n\ndata: %s\n\n", `{"type":"response.output_text.delta","delta":"partial"}`, tc.event)
		}))
		t.Cleanup(server.Close)

		model, err := chatgpt.New("model", providers.WithBaseURL(server.URL), providers.WithCredentials(providers.Static(http.Header{"Authorization": {"Bearer test"}})))
		if err != nil {
			t.Fatal(err)
		}

		if _, err := model.Generate(t.Context(), kit.ModelRequest{}); !errors.Is(err, tc.want) {
			t.Errorf("error = %v, want %v", err, tc.want)
		}
	}
}
