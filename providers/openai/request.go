package openai

import (
	"github.com/openai/openai-go/v3"
	sdk "github.com/openai/openai-go/v3/responses"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/providers/openai/responses"
)

func buildRequest(modelID string, req kit.ModelRequest) sdk.ResponseNewParams {
	params := responses.BaseRequest(modelID, req)
	params.Tools = convertRequestTools(req.Tools)

	if req.Config.Temperature != nil {
		params.Temperature = openai.Float(float64(*req.Config.Temperature))
	}

	if req.Config.MaxOutputTokens != nil {
		params.MaxOutputTokens = openai.Int(int64(*req.Config.MaxOutputTokens))
	}

	return params
}

func convertRequestTools(tools []kit.Tool) []sdk.ToolUnionParam {
	if len(tools) == 0 {
		return nil
	}

	result := make([]sdk.ToolUnionParam, 0, len(tools))
	for _, tool := range tools {
		def := tool.Definition()
		result = append(result, sdk.ToolUnionParam{
			OfFunction: &sdk.FunctionToolParam{
				Name:        def.Name,
				Description: openai.String(def.Description),
				Parameters:  def.Schema,
			},
		})
	}

	return result
}
