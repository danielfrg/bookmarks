//! The MCP endpoint: JSON-RPC messages over HTTP POST, one answer per request, no sessions.

pub mod tools;

use serde_json::{Value, json};

use tools::Failure;

/// Newest first; a client that asks for one of these gets it, and any other gets the newest.
const PROTOCOL_VERSIONS: [&str; 4] = ["2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"];

const INSTRUCTIONS: &str = "Bookmarks is a personal bookmark library with saved copies of each page. \
    Use search_bookmarks to find pages on a topic; it searches titles, tags, notes and the full saved \
    text. Search is keyword-based: when results are thin, try several phrasings, synonyms and related \
    terms before concluding nothing is saved. Read the few most relevant results with read_bookmark \
    rather than every hit, and page through long texts with next_offset. Query syntax: #tag, !unread, \
    !untagged, \"exact phrase\", and/or/not. Use add_bookmark only when asked to save a link.";

const PARSE_ERROR: i64 = -32700;
const INVALID_REQUEST: i64 = -32600;
const METHOD_NOT_FOUND: i64 = -32601;
const INVALID_PARAMS: i64 = -32602;
const INTERNAL_ERROR: i64 = -32603;

/// The answer to one message, or `None` for a notification, which has none.
pub async fn handle(body: &[u8]) -> Option<Value> {
    let Ok(message) = serde_json::from_slice::<Value>(body) else {
        return Some(error(Value::Null, PARSE_ERROR, "The body is not JSON."));
    };
    let Some(method) = message.get("method").and_then(Value::as_str) else {
        return Some(error(
            Value::Null,
            INVALID_REQUEST,
            "A single JSON-RPC request is expected.",
        ));
    };
    // A message without an id is a notification...
    let id = message.get("id").filter(|id| !id.is_null())?.clone();
    let params = message.get("params").cloned().unwrap_or(Value::Null);

    Some(match method {
        "initialize" => result(id, initialize(&params)),
        "ping" => result(id, json!({})),
        "tools/list" => result(id, json!({ "tools": tools::definitions() })),
        "tools/call" => call(id, &params).await,
        _ => error(id, METHOD_NOT_FOUND, "The method is not supported."),
    })
}

fn initialize(params: &Value) -> Value {
    let asked = params.get("protocolVersion").and_then(Value::as_str);
    let version = PROTOCOL_VERSIONS
        .into_iter()
        .find(|version| Some(*version) == asked)
        .unwrap_or(PROTOCOL_VERSIONS[0]);

    json!({
        "protocolVersion": version,
        "capabilities": { "tools": {} },
        "serverInfo": { "name": "bookmarks", "title": "Bookmarks", "version": env!("CARGO_PKG_VERSION") },
        "instructions": INSTRUCTIONS,
    })
}

async fn call(id: Value, params: &Value) -> Value {
    let Some(name) = params.get("name").and_then(Value::as_str) else {
        return error(id, INVALID_PARAMS, "The tool name is required.");
    };
    let arguments = match params.get("arguments") {
        None | Some(Value::Null) => json!({}),
        Some(arguments) => arguments.clone(),
    };

    match tools::call(name, arguments).await {
        Ok(output) => result(
            id,
            json!({
                "content": [{ "type": "text", "text": output.to_string() }],
                "structuredContent": output,
                "isError": false,
            }),
        ),
        Err(Failure::UnknownTool) => error(id, INVALID_PARAMS, "There is no tool with this name."),
        // The agent can read this and try again...
        Err(Failure::Refused(message)) => result(
            id,
            json!({ "content": [{ "type": "text", "text": message }], "isError": true }),
        ),
        Err(Failure::Internal(cause)) => {
            tracing::error!(tool = name, error = %cause, "MCP tool failed");

            error(id, INTERNAL_ERROR, "Bookmarks unavailable; try again.")
        }
    }
}

fn result(id: Value, result: Value) -> Value {
    json!({ "jsonrpc": "2.0", "id": id, "result": result })
}

fn error(id: Value, code: i64, message: &str) -> Value {
    json!({ "jsonrpc": "2.0", "id": id, "error": { "code": code, "message": message } })
}
