package openai

import (
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

type mockTool struct {
	name, description string
	schema            map[string]any
}

func (m *mockTool) Definition() kit.ToolDefinition {
	return kit.ToolDefinition{Name: m.name, Description: m.description, Schema: m.schema}
}

func (m *mockTool) Execute(_ *kit.RunContext, _ kit.ToolCall) (kit.ToolOutput, error) {
	return kit.ToolOutput{}, nil
}

func TestConvertRequestTools(t *testing.T) {
	t.Run("nil returns nil", func(t *testing.T) {
		if got := convertRequestTools(nil); got != nil {
			t.Errorf("expected nil, got %v", got)
		}
	})

	t.Run("empty slice returns nil", func(t *testing.T) {
		if got := convertRequestTools([]kit.Tool{}); got != nil {
			t.Errorf("expected nil, got %v", got)
		}
	})

	t.Run("single tool", func(t *testing.T) {
		schema := map[string]any{"type": "object"}
		tool := &mockTool{name: "search", description: "search the web", schema: schema}

		result := convertRequestTools([]kit.Tool{tool})

		if len(result) != 1 {
			t.Fatalf("len = %d, want 1", len(result))
		}

		fn := result[0].OfFunction
		if fn == nil {
			t.Fatal("OfFunction is nil")
		}

		if fn.Name != "search" {
			t.Errorf("Name = %q, want %q", fn.Name, "search")
		}

		if fn.Description.Value != "search the web" {
			t.Errorf("Description = %q, want %q", fn.Description.Value, "search the web")
		}

		if fn.Parameters == nil {
			t.Error("Parameters is nil")
		}
	})

	t.Run("multiple tools preserve order", func(t *testing.T) {
		tools := []kit.Tool{
			&mockTool{name: "tool_a"},
			&mockTool{name: "tool_b"},
			&mockTool{name: "tool_c"},
		}

		result := convertRequestTools(tools)

		if len(result) != 3 {
			t.Fatalf("len = %d, want 3", len(result))
		}

		for i, want := range []string{"tool_a", "tool_b", "tool_c"} {
			if got := result[i].OfFunction.Name; got != want {
				t.Errorf("result[%d].Name = %q, want %q", i, got, want)
			}
		}
	})
}

func TestToolHistoryAndGenerationOptions(t *testing.T) {
	t.Parallel()

	call := kit.NewToolCall("call", "read", map[string]any{})
	req := kit.ModelRequest{
		Messages: []kit.Message{kit.NewModelMessage(kit.NewToolCallContent(call))},
		Tools:    []kit.Tool{&mockTool{name: "read", schema: map[string]any{"type": "object"}}},
		Config:   kit.GenerationConfig{Temperature: new(float32(0.4)), MaxOutputTokens: new(int32(100))},
	}

	api := buildRequest("model", req)
	if api.Tools[0].OfFunction.Name != call.Name || api.Input.OfInputItemList[0].OfFunctionCall.Namespace.Valid() || !api.Temperature.Valid() || !api.MaxOutputTokens.Valid() {
		t.Fatal("unexpected changes to API request")
	}
}
