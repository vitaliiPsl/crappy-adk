package chatgpt

import (
	"github.com/openai/openai-go/v3"
	sdk "github.com/openai/openai-go/v3/responses"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/providers/openai/responses"
)

const toolNamespace = "functions"

func buildRequest(modelID string, req kit.ModelRequest) sdk.ResponseNewParams {
	params := responses.BaseRequest(modelID, req)

	params.Tools = convertRequestTools(req.Tools)
	for _, item := range params.Input.OfInputItemList {
		if call := item.OfFunctionCall; call != nil {
			call.Namespace = openai.String(toolNamespace)
		}
	}

	return params
}

func convertRequestTools(tools []kit.Tool) []sdk.ToolUnionParam {
	if len(tools) == 0 {
		return nil
	}

	functions := make([]sdk.NamespaceToolToolUnionParam, 0, len(tools))
	for _, tool := range tools {
		def := tool.Definition()
		functions = append(functions, sdk.NamespaceToolToolUnionParam{
			OfFunction: &sdk.NamespaceToolToolFunctionParam{
				Name:        def.Name,
				Description: openai.String(def.Description),
				Parameters:  def.Schema,
				Strict:      openai.Bool(false),
			},
		})
	}

	return []sdk.ToolUnionParam{sdk.ToolParamOfNamespace("Tools provided by the agent", toolNamespace, functions)}
}
