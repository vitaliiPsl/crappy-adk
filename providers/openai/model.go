package openai

import (
	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/providers"
	"github.com/vitaliiPsl/crappy-adk/providers/openai/responses"
)

// Model uses the OpenAI Responses API.
type Model struct {
	*responses.Model
}

func New(id string, opts ...providers.ModelOption) (kit.Model, error) {
	options := providers.ModelOptions{}
	for _, opt := range opts {
		opt(&options)
	}

	return &Model{responses.NewModel(id, buildRequest, options)}, nil
}
