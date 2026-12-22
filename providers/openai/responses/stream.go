package responses

import (
	"context"
	"slices"
	"strings"

	"github.com/openai/openai-go/v3/responses"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

func newStream(ctx context.Context, model *Model, request kit.ModelRequest) *kit.Stream[kit.ModelEvent, kit.ModelResponse] {
	return kit.NewStream(func(emit kit.Emitter[kit.ModelEvent]) (kit.ModelResponse, error) {
		req := model.buildRequest(model.id, request)

		stream := model.client.Responses.NewStreaming(ctx, req)
		defer func() {
			_ = stream.Close()
		}()

		var (
			result        kit.ModelResponse
			outputContent []kit.Content
			contentEvents []kit.Content
			pendingText   strings.Builder
		)
		for stream.Next() {
			current := stream.Current()
			event := current.AsAny()

			switch e := event.(type) {
			case responses.ResponseCompletedEvent, responses.ResponseIncompleteEvent, responses.ResponseFailedEvent:
				response, err := convertResponse(&current.Response)
				if err != nil {
					return result, err
				}

				result = response
			case responses.ResponseOutputItemDoneEvent:
				if e.Item.Type == "function_call" && e.Item.Status == "incomplete" {
					continue
				}

				converted, err := convertResponseContent(e.Item)
				if err != nil {
					return result, err
				}

				outputContent = append(outputContent, converted...)
			case responses.ResponseTextDeltaEvent:
				pendingText.WriteString(e.Delta)
			case responses.ResponseTextDoneEvent:
				pendingText.Reset()

				contentEvents = append(contentEvents, kit.NewTextContent(e.Text))
			case responses.ResponseReasoningSummaryTextDoneEvent:
				contentEvents = append(contentEvents, kit.NewThinkingContent(e.ItemID, e.Text, ""))
			}

			if err := handleStreamEvent(event, emit); err != nil {
				return result, err
			}
		}

		if err := stream.Err(); err != nil {
			return result, mapError(err)
		}

		result = finalizeStreamResponse(result, outputContent, contentEvents)
		if pendingText.Len() > 0 && result.Message.TextContent() == nil {
			result.Message.Content = append(result.Message.Content, kit.NewTextContent(pendingText.String()))
		}

		return result, nil
	})
}

func finalizeStreamResponse(result kit.ModelResponse, outputContent, contentEvents []kit.Content) kit.ModelResponse {
	if result.FinishReason == "" {
		result.FinishReason = kit.FinishReasonUnknown
	}

	if len(result.Message.Content) == 0 {
		if len(outputContent) == 0 {
			outputContent = contentEvents
		}

		result.Message = kit.NewModelMessage(outputContent...)
	}

	if result.FinishReason != kit.FinishReasonStop && result.FinishReason != kit.FinishReasonToolCall {
		result.Message.Content = slices.DeleteFunc(result.Message.Content, func(content kit.Content) bool {
			return content.Type == kit.ContentTypeToolCall
		})
	}

	if result.FinishReason == kit.FinishReasonStop && len(result.Message.ToolCalls()) > 0 {
		result.FinishReason = kit.FinishReasonToolCall
	}

	return result
}

func handleStreamEvent(
	event any,
	emit kit.Emitter[kit.ModelEvent],
) error {
	switch e := event.(type) {
	case responses.ResponseContentPartAddedEvent:
		return emitStreamContentStarted(e, emit)
	case responses.ResponseTextDeltaEvent:
		return emit.Emit(kit.NewModelContentDeltaEvent(kit.NewTextContent(e.Delta)))
	case responses.ResponseTextDoneEvent:
		return emit.Emit(kit.NewModelContentDoneEvent(kit.NewTextContent(e.Text)))
	case responses.ResponseReasoningSummaryPartAddedEvent:
		return emit.Emit(kit.NewModelContentStartedEvent(kit.NewThinkingContent(e.ItemID, e.Part.Text, "")))
	case responses.ResponseReasoningSummaryTextDeltaEvent:
		return emit.Emit(kit.NewModelContentDeltaEvent(kit.NewThinkingContent(e.ItemID, e.Delta, "")))
	case responses.ResponseReasoningSummaryTextDoneEvent:
		return emit.Emit(kit.NewModelContentDoneEvent(kit.NewThinkingContent(e.ItemID, e.Text, "")))
	case responses.ResponseOutputItemAddedEvent:
		return emitOutputItemStarted(e, emit)
	case responses.ResponseOutputItemDoneEvent:
		return emitOutputItemDone(e, emit)
	case responses.ResponseErrorEvent:
		return mapStreamError(e.Code, e.Message)
	default:
		return nil
	}
}

func emitStreamContentStarted(
	event responses.ResponseContentPartAddedEvent,
	emit kit.Emitter[kit.ModelEvent],
) error {
	if event.Part.Type != "output_text" {
		return nil
	}

	return emit.Emit(kit.NewModelContentStartedEvent(kit.NewTextContent(event.Part.Text)))
}

func emitOutputItemStarted(
	event responses.ResponseOutputItemAddedEvent,
	emit kit.Emitter[kit.ModelEvent],
) error {
	if _, ok := event.Item.AsAny().(responses.ResponseFunctionToolCall); !ok {
		return nil
	}

	contents, err := convertResponseContent(event.Item)
	if err != nil {
		return err
	}

	for _, content := range contents {
		if err := emit.Emit(kit.NewModelContentStartedEvent(content)); err != nil {
			return err
		}
	}

	return nil
}

func emitOutputItemDone(
	event responses.ResponseOutputItemDoneEvent,
	emit kit.Emitter[kit.ModelEvent],
) error {
	if _, ok := event.Item.AsAny().(responses.ResponseFunctionToolCall); !ok {
		return nil
	}

	contents, err := convertResponseContent(event.Item)
	if err != nil {
		return err
	}

	for _, content := range contents {
		if err := emit.Emit(kit.NewModelContentDoneEvent(content)); err != nil {
			return err
		}
	}

	return nil
}
