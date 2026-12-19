package openai

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

const emptyToolResultText = "(no output)"

func blank(text string) bool {
	return strings.TrimSpace(text) == ""
}

func convertRequestTools(tools []kit.Tool) []responses.ToolUnionParam {
	if len(tools) == 0 {
		return nil
	}

	result := make([]responses.ToolUnionParam, 0, len(tools))
	for _, tool := range tools {
		def := tool.Definition()
		result = append(result, responses.ToolUnionParam{
			OfFunction: &responses.FunctionToolParam{
				Name:        def.Name,
				Description: openai.String(def.Description),
				Parameters:  def.Schema,
			},
		})
	}

	return result
}

func convertRequestMessages(messages []kit.Message) responses.ResponseInputParam {
	reqMessages := make(responses.ResponseInputParam, 0, len(messages))
	for _, msg := range messages {
		reqMessages = append(reqMessages, convertRequestMessage(msg)...)
	}

	return reqMessages
}

func convertRequestMessage(msg kit.Message) responses.ResponseInputParam {
	switch msg.Role {
	case kit.RoleTool:
		return convertRequestToolMessage(msg)
	case kit.RoleModel:
		return convertAssistantRequestMessage(msg)
	default:
		return convertRequestUserMessage(msg)
	}
}

func convertRequestUserMessage(msg kit.Message) responses.ResponseInputParam {
	list := make(responses.ResponseInputMessageContentListParam, 0, len(msg.Content))
	for _, c := range msg.Content {
		item, ok := convertRequestContentListItem(c)
		if ok {
			list = append(list, item)
		}
	}

	if len(list) == 0 {
		return nil
	}

	return []responses.ResponseInputItemUnionParam{{
		OfMessage: &responses.EasyInputMessageParam{
			Role:    responses.EasyInputMessageRoleUser,
			Content: responses.EasyInputMessageContentUnionParam{OfInputItemContentList: list},
		},
	}}
}

func convertAssistantRequestMessage(msg kit.Message) responses.ResponseInputParam {
	items := make(responses.ResponseInputParam, 0, len(msg.Content))
	for _, c := range msg.Content {
		if item, ok := convertRequestContentItem(c, responses.EasyInputMessageRoleAssistant); ok {
			items = append(items, item)
		}
	}

	return items
}

func convertRequestToolMessage(msg kit.Message) responses.ResponseInputParam {
	items := make(responses.ResponseInputParam, 0, len(msg.Content))
	for _, c := range msg.Content {
		if item, ok := convertRequestContentItem(c, ""); ok {
			items = append(items, item)
		}
	}

	return items
}

func convertRequestContentItem(content kit.Content, role responses.EasyInputMessageRole) (responses.ResponseInputItemUnionParam, bool) {
	switch content.Type {
	case kit.ContentTypeText:
		if content.Text == nil || blank(content.Text.Text) {
			return responses.ResponseInputItemUnionParam{}, false
		}

		return responses.ResponseInputItemUnionParam{
			OfMessage: &responses.EasyInputMessageParam{
				Role:    role,
				Content: responses.EasyInputMessageContentUnionParam{OfString: openai.String(content.Text.Text)},
			},
		}, true
	case kit.ContentTypeThinking:
		if content.Thinking == nil {
			return responses.ResponseInputItemUnionParam{}, false
		}

		t := content.Thinking

		// A reasoning item is replayed for its ID and encrypted content, so it is
		// dropped only when it carries neither, nor any summary text.
		if t.ID == "" && t.Signature == "" && blank(t.Text) {
			return responses.ResponseInputItemUnionParam{}, false
		}

		reasoning := responses.ResponseReasoningItemParam{
			ID: t.ID,
			Summary: []responses.ResponseReasoningItemSummaryParam{
				{Text: t.Text},
			},
		}
		if t.Signature != "" {
			reasoning.EncryptedContent = openai.String(t.Signature)
		}

		return responses.ResponseInputItemUnionParam{OfReasoning: &reasoning}, true
	case kit.ContentTypeImage, kit.ContentTypeAudio, kit.ContentTypeResource:
		item, ok := convertRequestContentListItem(content)
		if !ok {
			return responses.ResponseInputItemUnionParam{}, false
		}

		return responses.ResponseInputItemUnionParam{
			OfMessage: &responses.EasyInputMessageParam{
				Role:    role,
				Content: responses.EasyInputMessageContentUnionParam{OfInputItemContentList: responses.ResponseInputMessageContentListParam{item}},
			},
		}, true
	case kit.ContentTypeToolCall:
		if content.ToolCall == nil {
			return responses.ResponseInputItemUnionParam{}, false
		}

		tc := content.ToolCall

		argsJSON, err := json.Marshal(tc.Arguments)
		if err != nil {
			return responses.ResponseInputItemUnionParam{}, false
		}

		return responses.ResponseInputItemUnionParam{
			OfFunctionCall: &responses.ResponseFunctionToolCallParam{
				CallID:    tc.ID,
				Name:      tc.Name,
				Arguments: string(argsJSON),
			},
		}, true
	case kit.ContentTypeToolResult:
		if content.ToolResult == nil {
			return responses.ResponseInputItemUnionParam{}, false
		}

		tr := content.ToolResult

		return responses.ResponseInputItemUnionParam{
			OfFunctionCallOutput: &responses.ResponseInputItemFunctionCallOutputParam{
				CallID: tr.Call.ID,
				Output: convertFunctionCallOutput(tr),
			},
		}, true
	case kit.ContentTypeSummary:
		if content.Summary == nil || blank(content.Summary.Text) {
			return responses.ResponseInputItemUnionParam{}, false
		}

		return responses.ResponseInputItemUnionParam{
			OfMessage: &responses.EasyInputMessageParam{
				Role:    role,
				Content: responses.EasyInputMessageContentUnionParam{OfString: openai.String(content.Summary.Text)},
			},
		}, true
	}

	return responses.ResponseInputItemUnionParam{}, false
}

func convertRequestContentListItem(content kit.Content) (responses.ResponseInputContentUnionParam, bool) {
	switch content.Type {
	case kit.ContentTypeText:
		if content.Text == nil || blank(content.Text.Text) {
			return responses.ResponseInputContentUnionParam{}, false
		}

		return responses.ResponseInputContentParamOfInputText(content.Text.Text), true
	case kit.ContentTypeSummary:
		if content.Summary == nil || blank(content.Summary.Text) {
			return responses.ResponseInputContentUnionParam{}, false
		}

		return responses.ResponseInputContentParamOfInputText(content.Summary.Text), true
	case kit.ContentTypeImage:
		image, ok := convertInputImage(content.Image)

		return responses.ResponseInputContentUnionParam{OfInputImage: image}, ok
	case kit.ContentTypeResource:
		if content.Resource == nil {
			return responses.ResponseInputContentUnionParam{}, false
		}

		if content.Resource.Text != "" {
			return responses.ResponseInputContentParamOfInputText(content.Resource.Text), true
		}

		if strings.HasPrefix(content.Resource.MIMEType, "image/") {
			image, ok := convertInputImage(&kit.Image{
				MIMEType: content.Resource.MIMEType,
				Data:     content.Resource.Blob,
				URI:      content.Resource.URI,
			})

			return responses.ResponseInputContentUnionParam{OfInputImage: image}, ok
		}

		file, ok := convertInputFile(content.Resource)

		return responses.ResponseInputContentUnionParam{OfInputFile: file}, ok
	case kit.ContentTypeAudio:
		text, ok := kit.ContentText(content)
		if !ok || blank(text) {
			return responses.ResponseInputContentUnionParam{}, false
		}

		return responses.ResponseInputContentParamOfInputText(text), true
	default:
		text, ok := kit.ContentText(content)
		if !ok || blank(text) {
			return responses.ResponseInputContentUnionParam{}, false
		}

		return responses.ResponseInputContentParamOfInputText(text), true
	}
}

func convertInputImage(image *kit.Image) (*responses.ResponseInputImageParam, bool) {
	if image == nil {
		return nil, false
	}

	out := &responses.ResponseInputImageParam{Detail: responses.ResponseInputImageDetailAuto}
	switch {
	case len(image.Data) > 0:
		out.ImageURL = openai.String(dataURL(image.MIMEType, image.Data))
	case image.URI != "":
		out.ImageURL = openai.String(image.URI)
	default:
		return nil, false
	}

	return out, true
}

func convertInputFile(resource *kit.Resource) (*responses.ResponseInputFileParam, bool) {
	if resource == nil {
		return nil, false
	}

	out := &responses.ResponseInputFileParam{
		Detail:   responses.ResponseInputFileDetailLow,
		Filename: openai.String(resourceFilename(resource)),
	}

	switch {
	case len(resource.Blob) > 0:
		out.FileData = openai.String(base64.StdEncoding.EncodeToString(resource.Blob))
	case resource.URI != "":
		out.FileURL = openai.String(resource.URI)
	default:
		return nil, false
	}

	return out, true
}

func convertFunctionCallOutput(result *kit.ToolResult) responses.ResponseInputItemFunctionCallOutputOutputUnionParam {
	items := convertFunctionCallOutputItems(result)
	if len(items) > 0 {
		return responses.ResponseInputItemFunctionCallOutputOutputUnionParam{OfResponseFunctionCallOutputItemArray: items}
	}

	text := toolResultText(result)
	if blank(text) {
		text = emptyToolResultText
	}

	return responses.ResponseInputItemFunctionCallOutputOutputUnionParam{OfString: openai.String(text)}
}

func convertFunctionCallOutputItems(result *kit.ToolResult) responses.ResponseFunctionCallOutputItemListParam {
	items := make(responses.ResponseFunctionCallOutputItemListParam, 0, len(result.Output.Content))
	for _, content := range result.Output.Content {
		if item, ok := convertFunctionCallOutputItem(content); ok {
			items = append(items, item)
		}
	}

	return items
}

func convertFunctionCallOutputItem(content kit.Content) (responses.ResponseFunctionCallOutputItemUnionParam, bool) {
	switch content.Type {
	case kit.ContentTypeText:
		if content.Text == nil || blank(content.Text.Text) {
			return responses.ResponseFunctionCallOutputItemUnionParam{}, false
		}

		return responses.ResponseFunctionCallOutputItemParamOfInputText(content.Text.Text), true
	case kit.ContentTypeImage:
		image, ok := convertFunctionOutputImage(content.Image)

		return responses.ResponseFunctionCallOutputItemUnionParam{OfInputImage: image}, ok
	case kit.ContentTypeResource:
		if content.Resource == nil {
			return responses.ResponseFunctionCallOutputItemUnionParam{}, false
		}

		if content.Resource.Text != "" {
			return responses.ResponseFunctionCallOutputItemParamOfInputText(content.Resource.Text), true
		}

		if strings.HasPrefix(content.Resource.MIMEType, "image/") {
			image, ok := convertFunctionOutputImage(&kit.Image{
				MIMEType: content.Resource.MIMEType,
				Data:     content.Resource.Blob,
				URI:      content.Resource.URI,
			})

			return responses.ResponseFunctionCallOutputItemUnionParam{OfInputImage: image}, ok
		}

		file, ok := convertFunctionOutputFile(content.Resource)

		return responses.ResponseFunctionCallOutputItemUnionParam{OfInputFile: file}, ok
	case kit.ContentTypeAudio:
		text, ok := kit.ContentText(content)
		if !ok || blank(text) {
			return responses.ResponseFunctionCallOutputItemUnionParam{}, false
		}

		return responses.ResponseFunctionCallOutputItemParamOfInputText(text), true
	default:
		text, ok := kit.ContentText(content)
		if !ok || blank(text) {
			return responses.ResponseFunctionCallOutputItemUnionParam{}, false
		}

		return responses.ResponseFunctionCallOutputItemParamOfInputText(text), true
	}
}

func convertFunctionOutputImage(image *kit.Image) (*responses.ResponseInputImageContentParam, bool) {
	if image == nil {
		return nil, false
	}

	out := &responses.ResponseInputImageContentParam{Detail: responses.ResponseInputImageContentDetailAuto}
	switch {
	case len(image.Data) > 0:
		out.ImageURL = openai.String(dataURL(image.MIMEType, image.Data))
	case image.URI != "":
		out.ImageURL = openai.String(image.URI)
	default:
		return nil, false
	}

	return out, true
}

func convertFunctionOutputFile(resource *kit.Resource) (*responses.ResponseInputFileContentParam, bool) {
	if resource == nil {
		return nil, false
	}

	out := &responses.ResponseInputFileContentParam{
		Detail:   responses.ResponseInputFileContentDetailLow,
		Filename: openai.String(resourceFilename(resource)),
	}

	switch {
	case len(resource.Blob) > 0:
		out.FileData = openai.String(base64.StdEncoding.EncodeToString(resource.Blob))
	case resource.URI != "":
		out.FileURL = openai.String(resource.URI)
	default:
		return nil, false
	}

	return out, true
}

func toolResultText(result *kit.ToolResult) string {
	if result.Error != "" {
		return result.Error
	}

	if text := kit.ContentsText(result.Output.Content); text != "" {
		return text
	}

	if result.Output.Structured == nil {
		return ""
	}

	data, err := json.Marshal(result.Output.Structured)
	if err != nil {
		return ""
	}

	return string(data)
}

func dataURL(mimeType string, data []byte) string {
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func resourceFilename(resource *kit.Resource) string {
	switch {
	case resource.Name != "":
		return resource.Name
	case resource.Title != "":
		return resource.Title
	case resource.URI != "":
		parts := strings.Split(strings.TrimRight(resource.URI, "/"), "/")
		if len(parts) > 0 && parts[len(parts)-1] != "" {
			return parts[len(parts)-1]
		}
	}

	return "resource"
}

func convertRequestReasoningEffort(level kit.ThinkingLevel) shared.ReasoningEffort {
	switch level {
	case kit.ThinkingLevelLow:
		return shared.ReasoningEffortLow
	case kit.ThinkingLevelMedium:
		return shared.ReasoningEffortMedium
	case kit.ThinkingLevelHigh:
		return shared.ReasoningEffortHigh
	default:
		return shared.ReasoningEffortMedium
	}
}

func convertResponse(resp *responses.Response) (kit.ModelResponse, error) {
	if err := responseError(resp); err != nil {
		return kit.ModelResponse{}, err
	}

	content := make([]kit.Content, 0, len(resp.Output))

	for _, item := range resp.Output {
		if resp.Status == responses.ResponseStatusIncomplete && item.Type == "function_call" {
			continue
		}

		converted, err := convertResponseContent(item)
		if err != nil {
			return kit.ModelResponse{}, err
		}

		content = append(content, converted...)
	}

	message := kit.NewModelMessage(content...)

	return kit.ModelResponse{
		Message:      message,
		FinishReason: convertResponseFinishReason(resp, message),
		Usage:        convertResponseUsage(resp),
	}, nil
}

func convertResponseContent(item responses.ResponseOutputItemUnion) ([]kit.Content, error) {
	switch item := item.AsAny().(type) {
	case responses.ResponseOutputMessage:
		var parts []kit.Content
		for _, part := range item.Content {
			if part.Refusal != "" {
				parts = append(parts, kit.NewTextContent(part.Refusal))
			} else if part.Text != "" {
				parts = append(parts, kit.NewTextContent(part.Text))
			}
		}

		return parts, nil

	case responses.ResponseReasoningItem:
		var reasoningText strings.Builder
		for _, summary := range item.Summary {
			reasoningText.WriteString(summary.Text)
		}

		return []kit.Content{kit.NewThinkingContent(item.ID, reasoningText.String(), item.EncryptedContent)}, nil

	case responses.ResponseFunctionToolCall:
		call, err := convertResponseToolCall(item)
		if err != nil {
			return nil, err
		}

		return []kit.Content{kit.NewToolCallContent(call)}, nil
	}

	return nil, nil
}

func convertResponseToolCall(item responses.ResponseFunctionToolCall) (kit.ToolCall, error) {
	var args map[string]any
	if s := item.Arguments; s != "" {
		if err := json.Unmarshal([]byte(s), &args); err != nil {
			return kit.ToolCall{}, fmt.Errorf(
				"%w: tool call %q arguments: %v",
				kit.ErrInvalidOutput, item.Name, err,
			)
		}
	}

	return kit.ToolCall{
		ID:        item.CallID,
		Name:      item.Name,
		Arguments: args,
	}, nil
}

func convertResponseFinishReason(resp *responses.Response, message kit.Message) kit.FinishReason {
	switch resp.Status {
	case responses.ResponseStatusCompleted:
		for _, item := range resp.Output {
			for _, part := range item.Content {
				if part.Type == "refusal" {
					return kit.FinishReasonSafety
				}
			}
		}

		if len(message.ToolCalls()) > 0 {
			return kit.FinishReasonToolCall
		}

		return kit.FinishReasonStop
	case responses.ResponseStatusIncomplete:
		switch resp.IncompleteDetails.Reason {
		case "max_output_tokens":
			return kit.FinishReasonMaxTokens
		case "content_filter":
			return kit.FinishReasonSafety
		}

		return kit.FinishReasonUnknown
	default:
		return kit.FinishReasonUnknown
	}
}

func responseError(resp *responses.Response) error {
	if resp.Status != responses.ResponseStatusFailed {
		return nil
	}

	detail := strings.TrimSpace(resp.Error.Message)
	if detail == "" {
		detail = string(resp.Error.Code)
	}

	switch resp.Error.Code {
	case responses.ResponseErrorCodeServerError:
		return fmt.Errorf("%w: %s", kit.ErrServerError, detail)
	case responses.ResponseErrorCodeRateLimitExceeded:
		return fmt.Errorf("%w: %s", kit.ErrRateLimit, detail)
	default:
		return fmt.Errorf("%w: %s", kit.ErrInvalidRequest, detail)
	}
}

func convertResponseUsage(resp *responses.Response) kit.Usage {
	return kit.Usage{
		InputTokens:     resp.Usage.InputTokens,
		OutputTokens:    resp.Usage.OutputTokens,
		CacheReadTokens: resp.Usage.InputTokensDetails.CachedTokens,
		ReasoningTokens: resp.Usage.OutputTokensDetails.ReasoningTokens,
	}
}
