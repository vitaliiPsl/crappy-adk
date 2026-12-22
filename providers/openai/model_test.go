package openai_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/providers"
	"github.com/vitaliiPsl/crappy-adk/providers/openai"
)

func TestModelResolvesCredentialsForEveryRequest(t *testing.T) {
	var authorization []string

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		authorization = append(authorization, request.Header.Get("Authorization"))

		writeCompletedResponse(writer)
	}))
	t.Cleanup(server.Close)

	source := &rotatingCredentialsSource{}

	model, err := openai.New(
		"test-model",
		providers.WithBaseURL(server.URL),
		providers.WithCredentials(source),
	)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	for range 2 {
		if _, err := model.Generate(t.Context(), kit.ModelRequest{}); err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
	}

	want := []string{"Bearer token-1", "Bearer token-2"}
	if fmt.Sprint(authorization) != fmt.Sprint(want) {
		t.Fatalf("Authorization headers = %v, want %v", authorization, want)
	}
}

func TestModelSendsAPIKeyAsBearerToken(t *testing.T) {
	var authorization string

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		authorization = request.Header.Get("Authorization")

		writeCompletedResponse(writer)
	}))
	t.Cleanup(server.Close)

	model, err := openai.New(
		"test-model",
		providers.WithBaseURL(server.URL),
		providers.WithAPIKey("secret"),
	)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if _, err := model.Generate(t.Context(), kit.ModelRequest{}); err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	if authorization != "Bearer secret" {
		t.Fatalf("Authorization = %q, want Bearer secret", authorization)
	}
}

func TestModelGenerateUsesStreamingRequest(t *testing.T) {
	var stream bool

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Stream bool `json:"stream"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}

		stream = body.Stream

		writeCompletedResponse(writer)
	}))
	t.Cleanup(server.Close)

	model, err := openai.New("test-model", providers.WithBaseURL(server.URL))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if _, err := model.Generate(t.Context(), kit.ModelRequest{}); err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	if !stream {
		t.Fatal("stream = false, want true")
	}
}

func writeCompletedResponse(writer http.ResponseWriter) {
	writer.Header().Set("Content-Type", "text/event-stream")
	_, _ = writer.Write([]byte("data: {\"type\":\"response.completed\",\"sequence_number\":1,\"response\":{\"status\":\"completed\",\"output\":[]}}\n\n"))
}

type rotatingCredentialsSource struct {
	requests int
}

func (s *rotatingCredentialsSource) Headers(context.Context) (http.Header, error) {
	s.requests++

	return http.Header{
		"Authorization": {fmt.Sprintf("Bearer token-%d", s.requests)},
	}, nil
}

func TestModelPreservesStreamFinishReason(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name     string
		event    string
		response string
		want     kit.FinishReason
		text     string
	}{
		{
			"token limit", "response.incomplete",
			`{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[{"type":"message","content":[{"type":"output_text","text":"first half"}]},{"type":"function_call","arguments":"{"}]}`,
			kit.FinishReasonMaxTokens, "first half",
		},
		{
			"filtered", "response.incomplete",
			`{"status":"incomplete","incomplete_details":{"reason":"content_filter"},"output":[]}`,
			kit.FinishReasonSafety, "",
		},
		{
			"refusal", "response.completed",
			`{"status":"completed","output":[{"type":"message","content":[{"type":"refusal","refusal":"declined"}]}]}`,
			kit.FinishReasonSafety, "declined",
		},
		{
			"unknown", "response.incomplete",
			`{"status":"incomplete","incomplete_details":{"reason":"other"},"output":[]}`,
			kit.FinishReasonUnknown, "",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = fmt.Fprintf(w, "data: {\"type\":%q,\"sequence_number\":1,\"response\":%s}\n\n", test.event, test.response)
			}))
			t.Cleanup(server.Close)

			model, err := openai.New("test", providers.WithBaseURL(server.URL))
			if err != nil {
				t.Fatal(err)
			}

			got, err := model.Stream(t.Context(), kit.ModelRequest{}).Result()
			if err != nil {
				t.Fatal(err)
			}

			if got.FinishReason != test.want || kit.ContentsText(got.Message.Content) != test.text || len(got.Message.ToolCalls()) != 0 {
				t.Fatalf("response = %+v, want %q and %q", got, test.want, test.text)
			}
		})
	}
}

func TestModelKeepsPartialTextWhenStreamEndsWithoutCompletion(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintln(w, `data: {"type":"response.output_text.delta","sequence_number":1,"delta":"partial report"}`)
		_, _ = fmt.Fprintln(w)
	}))
	t.Cleanup(server.Close)

	model, err := openai.New("test", providers.WithBaseURL(server.URL))
	if err != nil {
		t.Fatal(err)
	}

	got, err := model.Stream(t.Context(), kit.ModelRequest{}).Result()
	if err != nil {
		t.Fatal(err)
	}

	if got.FinishReason != kit.FinishReasonUnknown || kit.ContentsText(got.Message.Content) != "partial report" {
		t.Fatalf("response = %+v", got)
	}
}
