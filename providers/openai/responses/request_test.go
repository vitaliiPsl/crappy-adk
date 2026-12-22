package responses

import (
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

func TestBuildRequestParamsStructuredOutput(t *testing.T) {
	schema := map[string]any{"type": "object"}
	params := BaseRequest("test-model", kit.ModelRequest{
		OutputSchema: &kit.OutputSchema{
			Name:        "assessment",
			Description: "Completed assessment",
			Schema:      schema,
		},
	})

	format := params.Text.Format.OfJSONSchema
	if format == nil {
		t.Fatal("structured output format is nil")
	}

	if format.Name != "assessment" || format.Description.Value != "Completed assessment" {
		t.Fatalf("format metadata = %+v", format)
	}

	if !format.Strict.Value {
		t.Fatal("strict = false, want true")
	}
}
