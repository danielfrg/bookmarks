package mcp

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// schema is the part of a JSON schema that names fields, in the order it lists them.
type schema struct {
	Properties properties `json:"properties"`
	Items      *schema    `json:"items"`
}

type properties []property

type property struct {
	name   string
	schema schema
}

func (p *properties) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	if _, err := dec.ReadToken(); err != nil {
		return err
	}
	for dec.PeekKind() != '}' {
		name, err := dec.ReadToken()
		if err != nil {
			return err
		}
		listed := property{name: name.String()}
		if err := json.UnmarshalDecode(dec, &listed.schema); err != nil {
			return err
		}
		*p = append(*p, listed)
	}
	_, err := dec.ReadToken()

	return err
}

func TestEachToolTakesAndAnswersWhatItsSchemasList(t *testing.T) {
	types := map[string]struct{ input, output reflect.Type }{
		"search_bookmarks": {reflect.TypeFor[searchInput](), reflect.TypeFor[searchOutput]()},
		"read_bookmark":    {reflect.TypeFor[readInput](), reflect.TypeFor[readOutput]()},
		"list_tags":        {reflect.TypeFor[struct{}](), reflect.TypeFor[tagsOutput]()},
		"add_bookmark":     {reflect.TypeFor[addInput](), reflect.TypeFor[addOutput]()},
	}

	var listed []struct {
		Name         string `json:"name"`
		InputSchema  schema `json:"inputSchema"`
		OutputSchema schema `json:"outputSchema"`
	}
	if err := json.Unmarshal(definitions, &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != len(types) {
		t.Fatalf("%d tools are listed, want %d", len(listed), len(types))
	}

	for _, tool := range listed {
		declared, ok := types[tool.Name]
		if !ok {
			t.Errorf("%s is listed and has no types here", tool.Name)
			continue
		}
		sameFields(t, tool.Name+" input", tool.InputSchema, declared.input)
		sameFields(t, tool.Name+" output", tool.OutputSchema, declared.output)
	}
}

// sameFields fails when the struct does not have the schema's properties, in the same order.
func sameFields(t *testing.T, where string, listed schema, declared reflect.Type) {
	t.Helper()

	for declared.Kind() == reflect.Pointer || declared.Kind() == reflect.Slice {
		declared = declared.Elem()
		if listed.Items != nil {
			listed = *listed.Items
		}
	}
	if declared.Kind() != reflect.Struct {
		if len(listed.Properties) > 0 {
			t.Errorf("%s: the schema lists properties of a %s", where, declared)
		}
		return
	}

	var want, got []string
	for _, property := range listed.Properties {
		want = append(want, property.name)
	}
	for field := range declared.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		got = append(got, name)
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s: the struct has %v, the schema lists %v", where, got, want)
		return
	}

	for i, property := range listed.Properties {
		sameFields(t, where+"."+property.name, property.schema, declared.Field(i).Type)
	}
}
