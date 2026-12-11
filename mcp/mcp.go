// Package mcp is the MCP endpoint: JSON-RPC messages over HTTP POST, one answer per request, no
// sessions.
package mcp

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"slices"
)

// Version is what the server reports about itself.
const Version = "0.1.0"

// Newest first; a client that asks for one of these gets it, and any other gets the newest.
var protocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

const instructions = "Bookmarks is a personal bookmark library with saved copies of each page. " +
	"Use search_bookmarks to find pages on a topic; it searches titles, tags, notes and the full saved " +
	"text. Search is keyword-based: when results are thin, try several phrasings, synonyms and related " +
	"terms before concluding nothing is saved. Read the few most relevant results with read_bookmark " +
	"rather than every hit, and page through long texts with next_offset. Query syntax: #tag, !unread, " +
	`!untagged, "exact phrase", and/or/not. Use add_bookmark only when asked to save a link.`

const (
	parseError     = -32700
	invalidRequest = -32600
	methodNotFound = -32601
	invalidParams  = -32602
	internalError  = -32603
)

var null = jsontext.Value("null")

type answer struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      jsontext.Value `json:"id"`
	Result  any            `json:"result,omitzero"`
	Error   *failure       `json:"error,omitzero"`
}

type failure struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type server struct {
	ProtocolVersion string       `json:"protocolVersion"`
	Capabilities    capabilities `json:"capabilities"`
	ServerInfo      serverInfo   `json:"serverInfo"`
	Instructions    string       `json:"instructions"`
}

type capabilities struct {
	Tools struct{} `json:"tools"`
}

type serverInfo struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Version string `json:"version"`
}

type toolList struct {
	Tools jsontext.Value `json:"tools"`
}

type content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolResult struct {
	Content           []content      `json:"content"`
	StructuredContent jsontext.Value `json:"structuredContent,omitzero"`
	IsError           bool           `json:"isError"`
}

// Handle returns the answer to one message; answered is false for a notification, which has none.
func Handle(ctx context.Context, body []byte) (response jsontext.Value, answered bool) {
	reply, answered := handle(ctx, body)
	if !answered {
		return nil, false
	}

	encoded, err := json.Marshal(reply)
	if err != nil {
		slog.ErrorContext(ctx, "MCP answer could not be encoded", "error", err)
		encoded, _ = json.Marshal(fail(reply.ID, internalError, "Bookmarks unavailable; try again."))
	}

	return encoded, true
}

func handle(ctx context.Context, body []byte) (answer, bool) {
	var parsed jsontext.Value
	if err := json.Unmarshal(body, &parsed, jsontext.AllowDuplicateNames(true)); err != nil {
		return fail(null, parseError, "The body is not JSON."), true
	}

	message := members(parsed)
	method, ok := text(message["method"])
	if !ok {
		return fail(null, invalidRequest, "A single JSON-RPC request is expected."), true
	}
	// A message without an id is a notification...
	id := message["id"]
	if len(id) == 0 || id.Kind() == 'n' {
		return answer{}, false
	}
	if err := id.Compact(); err != nil {
		return fail(null, invalidRequest, "A single JSON-RPC request is expected."), true
	}
	params := message["params"]

	switch method {
	case "initialize":
		return result(id, initialize(params)), true
	case "ping":
		return result(id, struct{}{}), true
	case "tools/list":
		return result(id, toolList{Tools: definitions}), true
	case "tools/call":
		return call(ctx, id, params), true
	default:
		return fail(id, methodNotFound, "The method is not supported."), true
	}
}

func initialize(params jsontext.Value) server {
	version := protocolVersions[0]
	if asked, ok := text(members(params)["protocolVersion"]); ok && slices.Contains(protocolVersions, asked) {
		version = asked
	}

	return server{
		ProtocolVersion: version,
		ServerInfo:      serverInfo{Name: "bookmarks", Title: "Bookmarks", Version: Version},
		Instructions:    instructions,
	}
}

func call(ctx context.Context, id, params jsontext.Value) answer {
	request := members(params)
	name, ok := text(request["name"])
	if !ok {
		return fail(id, invalidParams, "The tool name is required.")
	}
	arguments := request["arguments"]
	if len(arguments) == 0 || arguments.Kind() == 'n' {
		arguments = jsontext.Value("{}")
	}

	output, err := callTool(ctx, name, arguments)
	if err == nil {
		var encoded jsontext.Value
		if encoded, err = json.Marshal(output); err == nil {
			return result(id, toolResult{
				Content:           []content{{Type: "text", Text: string(encoded)}},
				StructuredContent: encoded,
			})
		}
	}

	if errors.Is(err, errUnknownTool) {
		return fail(id, invalidParams, "There is no tool with this name.")
	}
	// The agent can read this and try again...
	if refusal, ok := errors.AsType[*refusal](err); ok {
		return result(id, toolResult{
			Content: []content{{Type: "text", Text: refusal.message}},
			IsError: true,
		})
	}

	slog.ErrorContext(ctx, "MCP tool failed", "tool", name, "error", err)

	return fail(id, internalError, "Bookmarks unavailable; try again.")
}

func result(id jsontext.Value, result any) answer {
	return answer{JSONRPC: "2.0", ID: id, Result: result}
}

func fail(id jsontext.Value, code int, message string) answer {
	return answer{JSONRPC: "2.0", ID: id, Error: &failure{Code: code, Message: message}}
}

// members are the members of a JSON object; anything else has none.
func members(value jsontext.Value) map[string]jsontext.Value {
	if len(value) == 0 || value.Kind() != '{' {
		return nil
	}

	var object map[string]jsontext.Value
	if err := json.Unmarshal(value, &object, jsontext.AllowDuplicateNames(true)); err != nil {
		return nil
	}

	return object
}

func text(value jsontext.Value) (string, bool) {
	if len(value) == 0 || value.Kind() != '"' {
		return "", false
	}

	var text string
	if err := json.Unmarshal(value, &text); err != nil {
		return "", false
	}

	return text, true
}
