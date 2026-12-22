package chatgpt

import (
	"errors"

	"github.com/openai/openai-go/v3/option"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/providers"
	"github.com/vitaliiPsl/crappy-adk/providers/openai/responses"
)

// Model uses the Responses API with ChatGPT plan credentials.
type Model struct {
	*responses.Model
}

func New(id string, opts ...providers.ModelOption) (kit.Model, error) {
	options := providers.ModelOptions{}
	for _, opt := range opts {
		opt(&options)
	}

	if options.Credentials == nil {
		return nil, errors.New("ChatGPT plan credentials are required")
	}

	return &Model{responses.NewModel(id, buildRequest, options, option.WithMaxRetries(0))}, nil
}
