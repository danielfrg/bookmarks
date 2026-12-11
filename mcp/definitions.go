package mcp

import (
	"encoding/json/jsontext"
	"strings"
)

// definitions is the tools/list answer: each tool with its schemas.
var definitions = compact(strings.NewReplacer("$readOnly", readOnly, "$tags", tagList).Replace(`[
	{
		"name": "search_bookmarks",
		"description": "Search saved bookmarks by topic across titles, tags, notes and the full saved page text. Returns matches with a snippet, ordered by relevance. Keyword-based: retry with other phrasings when results are thin.",
		"annotations": $readOnly,
		"inputSchema": {
			"type": "object",
			"properties": {
				"query": { "type": "string", "description": "search text; supports #tag, !unread, !untagged, quoted phrases and and/or/not" },
				"limit": { "type": "integer", "description": "results per page, default 10, max 50" },
				"offset": { "type": "integer", "description": "results to skip; pass next_offset from the previous page" }
			},
			"required": ["query"]
		},
		"outputSchema": {
			"type": "object",
			"properties": {
				"results": {
					"type": "array",
					"items": {
						"type": "object",
						"properties": {
							"id": { "type": "integer" },
							"title": { "type": "string" },
							"url": { "type": "string" },
							"tags": $tags,
							"date_added": { "type": "string" },
							"snippet": { "type": "string" },
							"reader_status": { "type": "string", "description": "ok, failed or none; read_bookmark has text only when ok" }
						},
						"required": ["id", "title", "url", "tags", "date_added", "snippet", "reader_status"]
					}
				},
				"total": { "type": "integer" },
				"next_offset": { "type": ["integer", "null"] }
			},
			"required": ["results", "total", "next_offset"]
		}
	},
	{
		"name": "read_bookmark",
		"description": "Read a bookmark's saved page text as markdown, in pages. Continue with offset=next_offset until next_offset is null. reader_text is null when no text was extracted (see reader_status).",
		"annotations": $readOnly,
		"inputSchema": {
			"type": "object",
			"properties": {
				"id": { "type": "integer", "description": "bookmark id from search_bookmarks" },
				"offset": { "type": "integer", "description": "character offset into the text; pass next_offset to continue" },
				"max_chars": { "type": "integer", "description": "page size in characters, default 8000, max 30000" }
			},
			"required": ["id"]
		},
		"outputSchema": {
			"type": "object",
			"properties": {
				"id": { "type": "integer" },
				"url": { "type": "string" },
				"title": { "type": "string" },
				"description": { "type": "string" },
				"tags": $tags,
				"notes": { "type": "string" },
				"date_added": { "type": "string" },
				"reader_text": {
					"type": ["object", "null"],
					"properties": {
						"markdown": { "type": "string" },
						"offset": { "type": "integer" },
						"total_chars": { "type": "integer" },
						"next_offset": { "type": ["integer", "null"] },
						"word_count": { "type": "integer" }
					}
				},
				"reader_status": { "type": "string" },
				"reader_error": { "type": "string" }
			},
			"required": ["id", "url", "title", "description", "tags", "notes", "date_added", "reader_text", "reader_status"]
		}
	},
	{
		"name": "list_tags",
		"description": "List all tags with the number of bookmarks using each.",
		"annotations": $readOnly,
		"inputSchema": { "type": "object", "properties": {} },
		"outputSchema": {
			"type": "object",
			"properties": {
				"tags": {
					"type": "array",
					"items": {
						"type": "object",
						"properties": { "name": { "type": "string" }, "count": { "type": "integer" } },
						"required": ["name", "count"]
					}
				}
			},
			"required": ["tags"]
		}
	},
	{
		"name": "add_bookmark",
		"description": "Save a link. Only use when asked to save a link. Saving a URL that already exists keeps the existing bookmark: its tags, notes and title are preserved and any new tags are added.",
		"annotations": { "readOnlyHint": false, "idempotentHint": true, "destructiveHint": false, "openWorldHint": false },
		"inputSchema": {
			"type": "object",
			"properties": {
				"url": { "type": "string", "description": "http(s) URL to save" },
				"title": { "type": "string", "description": "optional; fetched from the page when omitted" },
				"tags": $tags,
				"notes": { "type": "string" },
				"unread": { "type": "boolean", "description": "mark as to-read" }
			},
			"required": ["url"]
		},
		"outputSchema": {
			"type": "object",
			"properties": {
				"id": { "type": "integer" },
				"created": { "type": "boolean", "description": "false when the URL was already saved and that bookmark was updated" },
				"url": { "type": "string" }
			},
			"required": ["id", "created", "url"]
		}
	}
]`))

const (
	readOnly = `{ "readOnlyHint": true, "idempotentHint": true, "destructiveHint": false, "openWorldHint": false }`
	tagList  = `{ "type": "array", "items": { "type": "string" } }`
)

func compact(text string) jsontext.Value {
	value := jsontext.Value(text)
	if err := value.Compact(); err != nil {
		panic(err)
	}

	return value
}
