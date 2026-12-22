package chatgpt

import (
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/kittest"
)

func TestChatGPTToolHistoryAndGenerationOptions(t *testing.T) {
	t.Parallel()

	call := kit.NewToolCall("call", "read", map[string]any{})
	req := kit.ModelRequest{
		Messages: []kit.Message{kit.NewModelMessage(kit.NewToolCallContent(call))},
		Tools:    []kit.Tool{kittest.NewTool(t, "read", "read a file")},
		Config:   kit.GenerationConfig{Temperature: new(float32(0.4)), MaxOutputTokens: new(int32(100))},
	}

	plan := buildRequest("model", req)

	namespace := plan.Tools[0].OfNamespace
	if namespace == nil || len(namespace.Tools) != 1 || namespace.Tools[0].OfFunction.Name != call.Name {
		t.Fatalf("namespace = %+v", namespace)
	}

	previous := plan.Input.OfInputItemList[0].OfFunctionCall
	if previous.Name != call.Name || !previous.Namespace.Valid() || previous.Namespace.Value != namespace.Name {
		t.Fatalf("previous call = %+v", previous)
	}

	if plan.Temperature.Valid() || plan.MaxOutputTokens.Valid() {
		t.Fatal("unsupported ChatGPT options")
	}
}
