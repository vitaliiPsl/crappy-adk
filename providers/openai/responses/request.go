package responses

import (
	"github.com/openai/openai-go/v3"
	sdk "github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

// BaseRequest converts history, instructions, reasoning and output schema.
// The provider adds its tools and generation parameters.
func BaseRequest(modelID string, req kit.ModelRequest) sdk.ResponseNewParams {
	params := sdk.ResponseNewParams{
		Model:        modelID,
		Instructions: openai.String(req.Instructions),
		Store:        openai.Bool(false),
		Input: sdk.ResponseNewParamsInputUnion{
			OfInputItemList: convertRequestMessages(req.Messages),
		},
	}

	gc := req.Config
	if gc.Thinking != nil && *gc.Thinking != kit.ThinkingDisabled {
		params.Reasoning = shared.ReasoningParam{
			Effort:  convertRequestReasoningEffort(*gc.Thinking),
			Summary: shared.ReasoningSummaryAuto,
		}
	}

	if req.OutputSchema != nil {
		format := sdk.ResponseFormatTextConfigParamOfJSONSchema(
			req.OutputSchema.Name,
			req.OutputSchema.Schema,
		)

		format.OfJSONSchema.Strict = openai.Bool(true)
		if req.OutputSchema.Description != "" {
			format.OfJSONSchema.Description = openai.String(req.OutputSchema.Description)
		}

		params.Text.Format = format
	}

	return params
}
