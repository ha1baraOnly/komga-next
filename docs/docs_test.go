package docs

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestGeneratedSwaggerKeepsCurrentPageContract(t *testing.T) {
	var spec struct {
		Paths map[string]map[string]struct {
			Parameters []struct{ Name string }
			Responses  map[string]json.RawMessage
		}
		Definitions map[string]json.RawMessage
	}
	if err := json.Unmarshal([]byte(SwaggerInfo.ReadDoc()), &spec); err != nil {
		t.Fatal(err)
	}
	operation, ok := spec.Paths["/api/v1/books/{id}/pages/{pageNumber}"]["get"]
	if !ok {
		t.Fatal("generated document lost the current page route")
	}
	parameters := map[string]bool{}
	for _, parameter := range operation.Parameters {
		parameters[parameter.Name] = true
	}
	for _, name := range []string{"zero_based", "contentNegotiation", "Range", "If-Range", "If-None-Match", "If-Match"} {
		if !parameters[name] {
			t.Errorf("generated page contract lost %s", name)
		}
	}
	for _, status := range []string{"200", "206", "304", "412", "416"} {
		if _, ok := operation.Responses[status]; !ok {
			t.Errorf("generated page contract lost status %s", status)
		}
	}
	for name := range spec.Definitions {
		if strings.HasPrefix(name, "temp_") {
			t.Errorf("temporary baseline/repro source leaked into public schema: %s", name)
		}
	}
}
