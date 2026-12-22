package responses

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/openai/openai-go/v3/responses"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

func mustParseOutputItem(t *testing.T, data string) responses.ResponseOutputItemUnion {
	t.Helper()

	var item responses.ResponseOutputItemUnion
	if err := json.Unmarshal([]byte(data), &item); err != nil {
		t.Fatalf("unmarshal output item: %v", err)
	}

	return item
}

func mustParseResponse(t *testing.T, data string) *responses.Response {
	t.Helper()

	var resp responses.Response
	if err := json.Unmarshal([]byte(data), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	return &resp
}

func TestConvertRequestContentListItem(t *testing.T) {
	t.Run("image bytes", func(t *testing.T) {
		item, ok := convertRequestContentListItem(kit.NewImageContent("image/png", []byte{1, 2, 3}))

		if !ok {
			t.Fatal("ok = false, want true")
		}

		if item.OfInputImage == nil {
			t.Fatal("OfInputImage is nil")
		}

		if item.OfInputImage.ImageURL.Value != "data:image/png;base64,AQID" {
			t.Errorf("ImageURL = %q, want data URL", item.OfInputImage.ImageURL.Value)
		}
	})

	t.Run("resource blob", func(t *testing.T) {
		item, ok := convertRequestContentListItem(kit.NewResourceContent(kit.Resource{
			Name:     "report.pdf",
			MIMEType: "application/pdf",
			Blob:     []byte{1, 2, 3},
		}))

		if !ok {
			t.Fatal("ok = false, want true")
		}

		if item.OfInputFile == nil {
			t.Fatal("OfInputFile is nil")
		}

		if item.OfInputFile.FileData.Value != "AQID" {
			t.Errorf("FileData = %q, want base64 file data", item.OfInputFile.FileData.Value)
		}

		if item.OfInputFile.Filename.Value != "report.pdf" {
			t.Errorf("Filename = %q, want report.pdf", item.OfInputFile.Filename.Value)
		}
	})

	t.Run("audio falls back to text", func(t *testing.T) {
		item, ok := convertRequestContentListItem(kit.NewAudioContent("audio/mpeg", []byte{1, 2, 3}))

		if !ok {
			t.Fatal("ok = false, want true")
		}

		if item.OfInputText == nil {
			t.Fatal("OfInputText is nil")
		}

		if item.OfInputText.Text != "[audio: audio/mpeg, 3 bytes]" {
			t.Errorf("Text = %q, want audio fallback", item.OfInputText.Text)
		}
	})
}

func TestConvertRequestDropsBlankText(t *testing.T) {
	t.Run("blank text item is dropped", func(t *testing.T) {
		if _, ok := convertRequestContentListItem(kit.NewTextContent(" \n ")); ok {
			t.Fatal("blank text was converted, want dropped")
		}
	})

	t.Run("user message with only blank text is dropped", func(t *testing.T) {
		items := convertRequestMessage(kit.NewUserMessage(kit.NewTextContent("")))

		if len(items) != 0 {
			t.Fatalf("len = %d, want 0", len(items))
		}
	})

	t.Run("assistant message with only blank text is dropped", func(t *testing.T) {
		items := convertRequestMessage(kit.NewModelMessage(kit.NewTextContent("   ")))

		if len(items) != 0 {
			t.Fatalf("len = %d, want 0", len(items))
		}
	})
}

func TestConvertRequestReasoningItem(t *testing.T) {
	tests := []struct {
		name                string
		id, text, signature string
		want                bool
	}{
		{name: "empty is dropped"},
		{name: "kept for encrypted content", signature: "enc", want: true},
		{name: "kept for id alone", id: "rs_1", want: true},
		{name: "kept for summary text", text: "thought", want: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			content := kit.NewThinkingContent(test.id, test.text, test.signature)

			item, ok := convertRequestContentItem(content, responses.EasyInputMessageRoleAssistant)
			if ok != test.want {
				t.Fatalf("converted = %v, want %v", ok, test.want)
			}

			if ok && item.OfReasoning == nil {
				t.Fatalf("item = %v, want a reasoning item", item)
			}
		})
	}
}

func TestConvertFunctionCallOutputEmpty(t *testing.T) {
	call := kit.NewToolCall("call_1", "bash", nil)

	for _, output := range []kit.ToolOutput{
		{},
		kit.NewToolOutput(kit.NewTextContent("")),
		kit.NewToolOutput(kit.NewTextContent(" \n ")),
	} {
		result := kit.NewToolResult(call, output, nil)

		got := convertFunctionCallOutput(&result)
		if got.OfString.Value != emptyToolResultText {
			t.Fatalf("output = %q, want %q", got.OfString.Value, emptyToolResultText)
		}
	}
}

func TestConvertResponseContent(t *testing.T) {
	t.Run("message single text part", func(t *testing.T) {
		item := mustParseOutputItem(t, `{
			"type": "message", "id": "msg_1", "role": "assistant", "status": "completed",
			"content": [{"type": "output_text", "text": "Hello!"}]
		}`)

		got := mustConvertResponseContent(t, item)

		if len(got) != 1 {
			t.Fatalf("len = %d, want 1", len(got))
		}

		if got[0].Type != kit.ContentTypeText {
			t.Errorf("Type = %q, want %q", got[0].Type, kit.ContentTypeText)
		}

		if got[0].Text.Text != "Hello!" {
			t.Errorf("Text = %q, want %q", got[0].Text.Text, "Hello!")
		}
	})

	t.Run("message multiple text parts", func(t *testing.T) {
		item := mustParseOutputItem(t, `{
			"type": "message", "id": "msg_1", "role": "assistant", "status": "completed",
			"content": [
				{"type": "output_text", "text": "Hello"},
				{"type": "output_text", "text": " world"}
			]
		}`)

		got := mustConvertResponseContent(t, item)

		if len(got) != 2 {
			t.Fatalf("len = %d, want 2", len(got))
		}

		if got[0].Text.Text != "Hello" {
			t.Errorf("got[0].Text = %q, want %q", got[0].Text.Text, "Hello")
		}

		if got[1].Text.Text != " world" {
			t.Errorf("got[1].Text = %q, want %q", got[1].Text.Text, " world")
		}
	})

	t.Run("message with no text parts", func(t *testing.T) {
		item := mustParseOutputItem(t, `{
			"type": "message", "id": "msg_1", "role": "assistant", "status": "completed",
			"content": []
		}`)

		if got := mustConvertResponseContent(t, item); len(got) != 0 {
			t.Errorf("expected empty, got %v", got)
		}
	})

	t.Run("reasoning", func(t *testing.T) {
		item := mustParseOutputItem(t, `{
			"type": "reasoning", "id": "reasoning_1",
			"summary": [{"type": "summary_text", "text": "I think..."}],
			"encrypted_content": "sig_xyz"
		}`)

		got := mustConvertResponseContent(t, item)

		if len(got) != 1 {
			t.Fatalf("len = %d, want 1", len(got))
		}

		if got[0].Type != kit.ContentTypeThinking {
			t.Errorf("Type = %q, want %q", got[0].Type, kit.ContentTypeThinking)
		}

		th := got[0].Thinking
		if th.ID != "reasoning_1" {
			t.Errorf("ID = %q, want %q", th.ID, "reasoning_1")
		}

		if th.Text != "I think..." {
			t.Errorf("Text = %q, want %q", th.Text, "I think...")
		}

		if th.Signature != "sig_xyz" {
			t.Errorf("Signature = %q, want %q", th.Signature, "sig_xyz")
		}
	})

	t.Run("function_call", func(t *testing.T) {
		item := mustParseOutputItem(t, `{
			"type": "function_call", "id": "item_1",
			"call_id": "call_abc", "name": "add",
			"arguments": "{\"a\": 1, \"b\": 2}"
		}`)

		got := mustConvertResponseContent(t, item)

		if len(got) != 1 {
			t.Fatalf("len = %d, want 1", len(got))
		}

		if got[0].Type != kit.ContentTypeToolCall {
			t.Errorf("Type = %q, want %q", got[0].Type, kit.ContentTypeToolCall)
		}

		tc := got[0].ToolCall
		if tc.ID != "call_abc" {
			t.Errorf("ID = %q, want %q", tc.ID, "call_abc")
		}

		if tc.Name != "add" {
			t.Errorf("Name = %q, want %q", tc.Name, "add")
		}

		if tc.Arguments["a"] != float64(1) || tc.Arguments["b"] != float64(2) {
			t.Errorf("Arguments = %v, want {a:1, b:2}", tc.Arguments)
		}
	})

	t.Run("unknown type returns nil", func(t *testing.T) {
		item := mustParseOutputItem(t, `{"type": "web_search_call", "id": "ws_1"}`)
		if got := mustConvertResponseContent(t, item); len(got) != 0 {
			t.Errorf("expected nil/empty, got %v", got)
		}
	})
}

func TestConvertResponseFinishReason(t *testing.T) {
	tests := []struct {
		name string
		json string
		want kit.FinishReason
	}{
		{
			name: "completed without tool calls",
			json: `{"status": "completed", "output": [{"type": "message", "id": "m1", "role": "assistant", "status": "completed", "content": []}]}`,
			want: kit.FinishReasonStop,
		},
		{
			name: "completed with function call",
			json: `{"status": "completed", "output": [{"type": "function_call", "id": "fc1", "call_id": "c1", "name": "fn", "arguments": "{}"}]}`,
			want: kit.FinishReasonToolCall,
		},
		{
			name: "incomplete max_output_tokens",
			json: `{"status": "incomplete", "incomplete_details": {"reason": "max_output_tokens"}, "output": []}`,
			want: kit.FinishReasonMaxTokens,
		},
		{
			name: "incomplete content_filter",
			json: `{"status": "incomplete", "incomplete_details": {"reason": "content_filter"}, "output": []}`,
			want: kit.FinishReasonSafety,
		},
		{
			name: "incomplete unknown reason",
			json: `{"status": "incomplete", "incomplete_details": {"reason": "something_else"}, "output": []}`,
			want: kit.FinishReasonUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := mustParseResponse(t, tt.json)
			if got := mustConvertResponse(t, resp).FinishReason; got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestConvertResponseRejectsUnparsableToolCallArguments(t *testing.T) {
	resp := mustParseResponse(t, `{
		"status": "completed",
		"output": [{"type": "function_call", "id": "fc1", "call_id": "c1", "name": "fn", "arguments": "{oops"}]
	}`)

	_, err := convertResponse(resp)
	if !errors.Is(err, kit.ErrInvalidOutput) {
		t.Fatalf("convertResponse() error = %v, want %v", err, kit.ErrInvalidOutput)
	}
}

func TestConvertResponseSurfacesFailedStatus(t *testing.T) {
	resp := mustParseResponse(t, `{
		"status": "failed",
		"error": {"code": "rate_limit_exceeded", "message": "slow down"},
		"output": []
	}`)

	_, err := convertResponse(resp)
	if !errors.Is(err, kit.ErrRateLimit) {
		t.Fatalf("convertResponse() error = %v, want %v", err, kit.ErrRateLimit)
	}

	if !strings.Contains(err.Error(), "slow down") {
		t.Fatalf("convertResponse() error = %v, want it to carry the provider message", err)
	}
}

func mustConvertResponse(t *testing.T, resp *responses.Response) kit.ModelResponse {
	t.Helper()

	converted, err := convertResponse(resp)
	if err != nil {
		t.Fatalf("convertResponse() error = %v", err)
	}

	return converted
}

func mustConvertResponseContent(
	t *testing.T,
	item responses.ResponseOutputItemUnion,
) []kit.Content {
	t.Helper()

	content, err := convertResponseContent(item)
	if err != nil {
		t.Fatalf("convertResponseContent() error = %v", err)
	}

	return content
}

func TestConvertResponseUsage(t *testing.T) {
	resp := mustParseResponse(t, `{
		"status": "completed",
		"output": [],
		"usage": {
			"input_tokens": 100,
			"output_tokens": 50,
			"total_tokens": 150,
			"input_tokens_details": {"cached_tokens": 30},
			"output_tokens_details": {"reasoning_tokens": 10}
		}
	}`)

	got := convertResponseUsage(resp)

	if got.InputTokens != 100 {
		t.Errorf("InputTokens = %d, want 100", got.InputTokens)
	}

	if got.OutputTokens != 50 {
		t.Errorf("OutputTokens = %d, want 50", got.OutputTokens)
	}

	if got.CacheReadTokens != 30 {
		t.Errorf("CacheReadTokens = %d, want 30", got.CacheReadTokens)
	}

	if got.ReasoningTokens != 10 {
		t.Errorf("ReasoningTokens = %d, want 10", got.ReasoningTokens)
	}
}
