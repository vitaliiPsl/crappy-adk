package responses

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"

	openaisdk "github.com/openai/openai-go/v3"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

func makeAPIError(statusCode int, code, message string) *openaisdk.Error {
	return &openaisdk.Error{
		StatusCode: statusCode,
		Code:       code,
		Message:    message,
		Request:    &http.Request{},
		Response:   &http.Response{StatusCode: statusCode},
	}
}

func makeAPIErrorWithBody(t *testing.T, statusCode int, body string) *openaisdk.Error {
	t.Helper()

	err := makeAPIError(statusCode, "", "")
	if jsonErr := json.Unmarshal([]byte(body), err); jsonErr != nil {
		t.Fatalf("makeAPIErrorWithBody: %v", jsonErr)
	}

	return err
}

func TestMapError(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		wantErr error
	}{
		{
			name:    "non-api error passes through",
			err:     fmt.Errorf("some other error"),
			wantErr: nil,
		},
		{
			name:    "401 maps to ErrAuthentication",
			err:     makeAPIError(401, "", "invalid api key"),
			wantErr: kit.ErrAuthentication,
		},
		{
			name:    "403 maps to ErrAuthentication",
			err:     makeAPIError(403, "", "forbidden"),
			wantErr: kit.ErrAuthentication,
		},
		{
			name:    "429 maps to ErrRateLimit",
			err:     makeAPIError(429, "", "rate limit exceeded"),
			wantErr: kit.ErrRateLimit,
		},
		{
			name:    "400 context_length_exceeded maps to ErrContextLength",
			err:     makeAPIError(400, "context_length_exceeded", "too many tokens"),
			wantErr: kit.ErrContextLength,
		},
		{
			name:    "400 other code maps to ErrInvalidRequest",
			err:     makeAPIError(400, "invalid_request_error", "bad param"),
			wantErr: kit.ErrInvalidRequest,
		},
		{
			name:    "500 maps to ErrServerError",
			err:     makeAPIError(500, "", "internal server error"),
			wantErr: kit.ErrServerError,
		},
		{
			name:    "502 maps to ErrServerError",
			err:     makeAPIError(502, "", "bad gateway"),
			wantErr: kit.ErrServerError,
		},
		{
			name:    "503 maps to ErrServerError",
			err:     makeAPIError(503, "", "service unavailable"),
			wantErr: kit.ErrServerError,
		},
		{
			name:    "504 maps to ErrServerError",
			err:     makeAPIError(504, "", "gateway timeout"),
			wantErr: kit.ErrServerError,
		},
		{
			name:    "unrecognised status passes through",
			err:     makeAPIError(422, "", "unprocessable"),
			wantErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapError(tt.err)

			if tt.wantErr == nil {
				if got != tt.err {
					t.Errorf("expected original error, got %v", got)
				}

				return
			}

			if !errors.Is(got, tt.wantErr) {
				t.Errorf("errors.Is(%v, %v) = false", got, tt.wantErr)
			}
		})
	}
}

func TestMapErrorUsesResponseDetailWhenMessageIsEmpty(t *testing.T) {
	err := makeAPIErrorWithBody(t, http.StatusBadRequest, `{"detail":"Store must be set to false"}`)

	got := mapError(err)

	if got.Error() != "invalid request: Store must be set to false" {
		t.Fatalf("mapError() = %q", got)
	}
}

func TestMapErrorFallsBackToHTTPStatus(t *testing.T) {
	got := mapError(makeAPIError(http.StatusBadRequest, "", ""))

	if got.Error() != "invalid request: Bad Request" {
		t.Fatalf("mapError() = %q", got)
	}
}
