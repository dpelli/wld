package engine

import (
	"encoding/json"
	"regexp"
	"testing"

	"wetland/internal/model"
)

// The UI reads lists and maps from the result directly (.length, .map, [key]),
// so the JSON must never contain null where a list or object is expected.
// prevalenceIndex is the one intentional null (PI not calculated).
func TestResultJSONHasNoNullCollections(t *testing.T) {
	e := loadEngine(t)
	nullField := regexp.MustCompile(`"([A-Za-z0-9-]+)":null`)
	empty := &model.Sheet{} // nothing entered at all: every slice and map starts nil
	for name, s := range map[string]*model.Sheet{"empty": empty, "blank": blankSheet(), "sample": sampleSheet()} {
		b, err := json.Marshal(e.Evaluate(s))
		if err != nil {
			t.Fatalf("%s: marshal: %v", name, err)
		}
		for _, m := range nullField.FindAllStringSubmatch(string(b), -1) {
			if m[1] != "prevalenceIndex" {
				t.Errorf("%s: %q is null in the evaluate result", name, m[1])
			}
		}
	}
}
