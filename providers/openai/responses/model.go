// Package responses provides the shared client and streaming implementation for OpenAI Responses API adapters.
package responses

import (
	"context"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	sdk "github.com/openai/openai-go/v3/responses"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/providers"
)

var _ kit.Model = (*Model)(nil)

// RequestBuilder translates an ADK request into the parameters supported by a provider.
type RequestBuilder func(modelID string, request kit.ModelRequest) sdk.ResponseNewParams

// Model streams Responses API requests constructed by a [RequestBuilder].
type Model struct {
	id           string
	config       kit.ModelConfig
	client       *openai.Client
	buildRequest RequestBuilder
}

// NewModel applies clientOptions before the configured endpoint and credentials.
func NewModel(id string, buildRequest RequestBuilder, options providers.ModelOptions, clientOptions ...option.RequestOption) *Model {
	if options.BaseURL != "" {
		clientOptions = append(clientOptions, option.WithBaseURL(options.BaseURL))
	}

	if credentials := resolveCredentials(options); credentials != nil {
		clientOptions = append(
			clientOptions,
			option.WithMiddleware(credentialsMiddleware(credentials)),
		)
	}

	client := openai.NewClient(clientOptions...)

	config := options.Config
	if config.ID == "" {
		config.ID = id
	}

	return &Model{
		id:           id,
		config:       config,
		client:       &client,
		buildRequest: buildRequest,
	}
}

// Config returns static metadata for this model.
func (m *Model) Config() kit.ModelConfig {
	return m.config
}

// Generate generates a response for the given request.
func (m *Model) Generate(ctx context.Context, request kit.ModelRequest) (kit.ModelResponse, error) {
	return m.Stream(ctx, request).Result()
}

// Stream streams a response for the given request.
func (m *Model) Stream(ctx context.Context, request kit.ModelRequest) *kit.Stream[kit.ModelEvent, kit.ModelResponse] {
	return newStream(ctx, m, request)
}
