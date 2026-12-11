package mcp

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strconv"
	"strings"
)

// field is one argument of a tool. Arguments a tool does not know are ignored.
type field struct {
	name     string
	required bool
	read     func(value jsontext.Value) error
}

// decode reads a tool's arguments into its fields; a failure is a refusal that says what is wrong.
func decode(arguments jsontext.Value, fields ...field) error {
	if arguments.Kind() != '{' {
		return invalidArguments(unexpected(arguments, "an object"))
	}

	seen := map[string]bool{}
	decoder := jsontext.NewDecoder(bytes.NewReader(arguments), jsontext.AllowDuplicateNames(true))
	if _, err := decoder.ReadToken(); err != nil {
		return invalidArguments(err)
	}
	for decoder.PeekKind() != '}' {
		token, err := decoder.ReadToken()
		if err != nil {
			return invalidArguments(err)
		}
		name := token.String()
		value, err := decoder.ReadValue()
		if err != nil {
			return invalidArguments(err)
		}

		for _, field := range fields {
			if field.name != name {
				continue
			}
			if err := field.read(value); err != nil {
				return invalidArguments(err)
			}
			seen[field.name] = true
		}
	}

	for _, field := range fields {
		if field.required && !seen[field.name] {
			return invalidArguments(fmt.Errorf("missing field `%s`", field.name))
		}
	}

	return nil
}

func invalidArguments(err error) error {
	return refused("Invalid arguments: %s", err)
}

func intoString(dst *string) func(jsontext.Value) error {
	return func(value jsontext.Value) error {
		if value.Kind() != '"' {
			return unexpected(value, "a string")
		}

		return json.Unmarshal(value, dst)
	}
}

func intoInteger(dst *int64) func(jsontext.Value) error {
	return func(value jsontext.Value) error {
		if value.Kind() != '0' || strings.ContainsAny(string(value), ".eE") {
			return unexpected(value, "i64")
		}

		parsed, err := strconv.ParseInt(string(value), 10, 64)
		if err != nil {
			return fmt.Errorf("invalid value: integer `%s`, expected i64", value)
		}
		*dst = parsed

		return nil
	}
}

func intoBool(dst *bool) func(jsontext.Value) error {
	return func(value jsontext.Value) error {
		if kind := value.Kind(); kind != 't' && kind != 'f' {
			return unexpected(value, "a boolean")
		}
		*dst = value.Kind() == 't'

		return nil
	}
}

func intoStrings(dst *[]string) func(jsontext.Value) error {
	return func(value jsontext.Value) error {
		if value.Kind() != '[' {
			return unexpected(value, "a sequence")
		}

		var items []jsontext.Value
		if err := json.Unmarshal(value, &items); err != nil {
			return err
		}
		list := make([]string, len(items))
		for i, item := range items {
			if err := intoString(&list[i])(item); err != nil {
				return err
			}
		}
		*dst = list

		return nil
	}
}

// optional reads a value that may be null, which leaves dst nil.
func optional[T any](dst **T, read func(*T) func(jsontext.Value) error) func(jsontext.Value) error {
	return func(value jsontext.Value) error {
		if value.Kind() == 'n' {
			*dst = nil
			return nil
		}

		var parsed T
		if err := read(&parsed)(value); err != nil {
			return err
		}
		*dst = &parsed

		return nil
	}
}

func intoOptionalString(dst **string) func(jsontext.Value) error {
	return optional(dst, intoString)
}

func intoOptionalInteger(dst **int64) func(jsontext.Value) error {
	return optional(dst, intoInteger)
}

func intoOptionalBool(dst **bool) func(jsontext.Value) error {
	return optional(dst, intoBool)
}

func intoOptionalStrings(dst **[]string) func(jsontext.Value) error {
	return optional(dst, intoStrings)
}

// unexpected says what a value is and what was expected in its place.
func unexpected(value jsontext.Value, expected string) error {
	var found string
	switch value.Kind() {
	case 'n':
		found = "null"
	case 't', 'f':
		found = fmt.Sprintf("boolean `%s`", value)
	case '"':
		found = "string " + string(value)
	case '0':
		found = fmt.Sprintf("integer `%s`", value)
		if strings.ContainsAny(string(value), ".eE") {
			found = fmt.Sprintf("floating point `%s`", value)
		}
	case '[':
		found = "sequence"
	default:
		found = "map"
	}

	return fmt.Errorf("invalid type: %s, expected %s", found, expected)
}
