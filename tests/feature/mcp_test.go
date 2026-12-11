package feature_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/services/archivefiles"
	"app/tests"
)

type mcpObject = map[string]any

// The endpoint as an agent on the same machine reaches it; it does not answer on other hosts.
const mcpURL = "http://localhost/mcp"

var mcpPing = mcpObject{"jsonrpc": "2.0", "id": 1, "method": "ping"}

func mcpOnAnotherHost(t *testing.T) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{
		"BOOKMARKS_MCP_ALLOWED_HOSTS": "Bookmarks.Example.com, [2001:db8::1]",
	}))
}

func mcpRPC(t *testing.T, client *laraveltest.Client, method string, params any) mcpObject {
	t.Helper()

	return client.PostJSON(mcpURL, mcpObject{"jsonrpc": "2.0", "id": 7, "method": method, "params": params}).
		AssertOK().
		JSON[mcpObject]()
}

// mcpCall calls a tool and returns what it answered, which must not be an error.
func mcpCall(t *testing.T, client *laraveltest.Client, tool string, arguments mcpObject) mcpObject {
	t.Helper()

	answer := mcpRPC(t, client, "tools/call", mcpObject{"name": tool, "arguments": arguments})
	result, _ := answer["result"].(mcpObject)
	if result["isError"] != false {
		t.Fatalf("%s answered %v", tool, answer)
	}

	output, _ := result["structuredContent"].(mcpObject)
	var text mcpObject
	if err := json.Unmarshal([]byte(mcpText(t, result)), &text); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(text, output) {
		t.Errorf("the text is %v, want the same output %v, for clients that only read text", text, output)
	}

	return output
}

// mcpRefusal calls a tool that must refuse, and returns its message.
func mcpRefusal(t *testing.T, client *laraveltest.Client, tool string, arguments mcpObject) string {
	t.Helper()

	answer := mcpRPC(t, client, "tools/call", mcpObject{"name": tool, "arguments": arguments})
	result, _ := answer["result"].(mcpObject)
	if result["isError"] != true {
		t.Fatalf("%s answered %v", tool, answer)
	}

	return mcpText(t, result)
}

func mcpText(t *testing.T, result mcpObject) string {
	t.Helper()

	content, _ := result["content"].([]any)
	if len(content) != 1 {
		t.Fatalf("the content is %v", result["content"])
	}
	text, _ := content[0].(mcpObject)["text"].(string)

	return text
}

func mcpErrorCode(answer mcpObject) any {
	failure, _ := answer["error"].(mcpObject)

	return failure["code"]
}

func mcpBookmark(t *testing.T, client *laraveltest.Client, url, title string, tags ...string) models.Bookmark {
	t.Helper()

	saved, err := actions.SaveBookmarkWith(
		client.Context(),
		url,
		db.Values{"title": title},
		tags,
		actions.CaptureNothing,
	)
	if err != nil {
		t.Fatal(err)
	}

	return saved.Bookmark
}

func mcpWithReaderText(t *testing.T, client *laraveltest.Client, bookmark models.Bookmark) {
	t.Helper()

	contents, err := os.ReadFile("testdata/article.html")
	if err != nil {
		t.Fatal(err)
	}
	_, err = actions.AddArchive(client.Context(), &bookmark, archivefiles.NewArchive{
		Source:      models.SourceExtension,
		ContentType: "text/html",
		DisplayName: "page.html",
		Contents:    contents,
	})
	if err != nil {
		t.Fatal(err)
	}

	client.Attempt(jobs.ExtractReaderText{Bookmark: bookmark}).AssertSucceeded()
}

const noOrigin = "-"

// mcpPingAt sends a ping to the MCP endpoint as it is reached at host, from a page of origin when given.
func mcpPingAt(client *laraveltest.Client, host, origin string) *webtest.Response {
	request := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	request.Host = host
	request.Header.Set("Content-Type", "application/json")
	if origin != noOrigin {
		request.Header.Set("Origin", origin)
	}

	return client.Do(request)
}

func TestAClientIsToldWhatTheServerIs(t *testing.T) {
	client := tests.New(t)

	answer := mcpRPC(t, client, "initialize", mcpObject{
		"protocolVersion": "2025-03-26",
		"capabilities":    mcpObject{},
		"clientInfo":      mcpObject{"name": "test", "version": "1"},
	})

	if answer["jsonrpc"] != "2.0" || answer["id"] != float64(7) {
		t.Errorf("answered %v", answer)
	}
	result := answer["result"].(mcpObject)
	if result["protocolVersion"] != "2025-03-26" {
		t.Errorf("the version is %v", result["protocolVersion"])
	}
	if name := result["serverInfo"].(mcpObject)["name"]; name != "bookmarks" {
		t.Errorf("the server is %v", name)
	}
	if !reflect.DeepEqual(result["capabilities"], mcpObject{"tools": mcpObject{}}) {
		t.Errorf("the capabilities are %v", result["capabilities"])
	}
	if instructions, _ := result["instructions"].(string); !strings.Contains(instructions, "search_bookmarks") {
		t.Errorf("the instructions are %q", instructions)
	}

	unknown := mcpRPC(t, client, "initialize", mcpObject{"protocolVersion": "1999-01-01"})
	if version := unknown["result"].(mcpObject)["protocolVersion"]; version != "2025-11-25" {
		t.Errorf("an unknown version got %v", version)
	}

	if pong := mcpRPC(t, client, "ping", mcpObject{})["result"]; !reflect.DeepEqual(pong, mcpObject{}) {
		t.Errorf("ping answered %v", pong)
	}
}

func TestANotificationGetsNoAnswer(t *testing.T) {
	client := tests.New(t)

	res := client.PostJSON(mcpURL, mcpObject{"jsonrpc": "2.0", "method": "notifications/initialized"})

	res.AssertAccepted()
	if len(res.Body) != 0 {
		t.Errorf("answered %q", res.Body)
	}
}

func TestWhatIsNotUnderstoodIsAJSONRPCError(t *testing.T) {
	client := tests.New(t)

	if code := mcpErrorCode(mcpRPC(t, client, "resources/list", mcpObject{})); code != float64(-32601) {
		t.Errorf("an unknown method is %v", code)
	}
	unknownTool := mcpRPC(t, client, "tools/call", mcpObject{"name": "delete_everything"})
	if code := mcpErrorCode(unknownTool); code != float64(-32602) {
		t.Errorf("an unknown tool is %v", code)
	}
	if code := mcpErrorCode(mcpRPC(t, client, "tools/call", mcpObject{})); code != float64(-32602) {
		t.Errorf("a call without a tool is %v", code)
	}

	// The framework turns away a JSON body it cannot read before the endpoint sees it.
	client.PostBody(mcpURL, "application/json", []byte("{nope")).AssertStatus(400)
	notJSON := client.PostBody(mcpURL, "text/plain", []byte("nope")).JSON[mcpObject]()
	if code := mcpErrorCode(notJSON); code != float64(-32700) {
		t.Errorf("a body that is not JSON is %v", code)
	}
	if id, sent := notJSON["id"]; !sent || id != nil {
		t.Errorf("the id is %v", id)
	}

	batch := client.PostJSON(mcpURL, []any{mcpPing}).JSON[mcpObject]()
	if code := mcpErrorCode(batch); code != float64(-32600) {
		t.Errorf("a batch is %v", code)
	}
}

func TestAMessageIsARequestANotificationOrNeither(t *testing.T) {
	client := tests.New(t)

	for _, message := range []any{
		mcpObject{"jsonrpc": "2.0", "id": 1},
		mcpObject{"jsonrpc": "2.0", "id": 1, "method": 5},
		mcpObject{"jsonrpc": "2.0", "id": 1, "method": nil},
		"ping",
	} {
		answer := client.PostJSON(mcpURL, message).AssertOK().JSON[mcpObject]()
		if id, sent := answer["id"]; mcpErrorCode(answer) != float64(-32600) || !sent || id != nil {
			t.Errorf("%v answered %v", message, answer)
		}
	}

	client.PostJSON(mcpURL, mcpObject{"jsonrpc": "2.0", "id": nil, "method": "ping"}).AssertAccepted()

	named := client.PostJSON(mcpURL, mcpObject{"jsonrpc": "2.0", "id": "a-1", "method": "ping", "params": nil}).
		JSON[mcpObject]()
	if named["id"] != "a-1" || !reflect.DeepEqual(named["result"], mcpObject{}) {
		t.Errorf("a request with a text id answered %v", named)
	}

	for _, params := range []any{mcpObject{"name": 5}, mcpObject{"name": nil}, []any{"list_tags"}, nil} {
		if code := mcpErrorCode(mcpRPC(t, client, "tools/call", params)); code != float64(-32602) {
			t.Errorf("a call with %v is %v", params, code)
		}
	}
	for _, params := range []any{nil, "2025-03-26", mcpObject{"protocolVersion": 5}} {
		version := mcpRPC(t, client, "initialize", params)["result"].(mcpObject)["protocolVersion"]
		if version != "2025-11-25" {
			t.Errorf("initialize with %v got %v", params, version)
		}
	}
}

func TestTheFourToolsAreListedWithTheirSchemas(t *testing.T) {
	client := tests.New(t)

	answer := mcpRPC(t, client, "tools/list", mcpObject{})
	tools := answer["result"].(mcpObject)["tools"].([]any)

	names := []string{}
	for _, listed := range tools {
		tool := listed.(mcpObject)
		name := tool["name"].(string)
		names = append(names, name)

		if description, _ := tool["description"].(string); description == "" {
			t.Errorf("%s has no description", name)
		}
		if tool["inputSchema"].(mcpObject)["type"] != "object" || tool["outputSchema"].(mcpObject)["type"] != "object" {
			t.Errorf("the schemas of %s are not objects", name)
		}
		annotations := tool["annotations"].(mcpObject)
		if annotations["readOnlyHint"] != (name != "add_bookmark") {
			t.Errorf("%s has readOnlyHint %v", name, annotations["readOnlyHint"])
		}
		if annotations["destructiveHint"] != false {
			t.Errorf("%s has destructiveHint %v", name, annotations["destructiveHint"])
		}
	}
	if want := []string{"search_bookmarks", "read_bookmark", "list_tags", "add_bookmark"}; !slices.Equal(names, want) {
		t.Errorf("the tools are %v, want %v", names, want)
	}
}

func TestSearchFindsBookmarksInPages(t *testing.T) {
	client := tests.New(t)
	for n := 1; n <= 3; n++ {
		mcpBookmark(t, client, fmt.Sprintf("https://example.com/rust/%d", n), fmt.Sprintf("Rust notes %d", n), "rust")
	}
	mcpBookmark(t, client, "https://example.com/go", "Go notes", "go")

	first := mcpCall(t, client, "search_bookmarks", mcpObject{"query": "rust", "limit": 2})
	if first["total"] != float64(3) || first["next_offset"] != float64(2) || len(first["results"].([]any)) != 2 {
		t.Errorf("the first page is %v", first)
	}
	hit := first["results"].([]any)[0].(mcpObject)
	if title, _ := hit["title"].(string); !strings.HasPrefix(title, "Rust notes") {
		t.Errorf("the title is %q", title)
	}
	if !reflect.DeepEqual(hit["tags"], []any{"rust"}) || hit["reader_status"] != "none" {
		t.Errorf("the hit is %v", hit)
	}
	if snippet, _ := hit["snippet"].(string); !strings.Contains(strings.ToLower(snippet), "rust") {
		t.Errorf("the snippet is %q", snippet)
	}
	if added, _ := hit["date_added"].(string); len(added) != len("2026-01-02T03:04:05Z") {
		t.Errorf("the date is %q", added)
	}

	second := mcpCall(t, client, "search_bookmarks", mcpObject{"query": "rust", "limit": 2, "offset": 2})
	if next, sent := second["next_offset"]; len(second["results"].([]any)) != 1 || !sent || next != nil {
		t.Errorf("the second page is %v", second)
	}

	tagged := mcpCall(t, client, "search_bookmarks", mcpObject{"query": "#go"})
	if tagged["total"] != float64(1) || tagged["results"].([]any)[0].(mcpObject)["url"] != "https://example.com/go" {
		t.Errorf("the tagged are %v", tagged)
	}

	nothing := mcpCall(t, client, "search_bookmarks", mcpObject{"query": "haskell"})
	if want := (mcpObject{"results": []any{}, "total": float64(0), "next_offset": nil}); !reflect.DeepEqual(nothing, want) {
		t.Errorf("no match is %v, want %v", nothing, want)
	}
}

func TestSearchRefusesWhatItCannotDo(t *testing.T) {
	client := tests.New(t)

	for _, arguments := range []mcpObject{{"query": "a", "limit": 51}, {"query": "a", "limit": -1}} {
		got := mcpRefusal(t, client, "search_bookmarks", arguments)
		if got != "Invalid arguments: The limit field must be between 0 and 50." {
			t.Errorf("%v is refused with %q", arguments, got)
		}
	}
	negative := mcpRefusal(t, client, "search_bookmarks", mcpObject{"query": "a", "offset": -1})
	if negative != "Invalid arguments: The offset field must be at least 0." {
		t.Errorf("a negative offset is refused with %q", negative)
	}
	if got := mcpRefusal(t, client, "search_bookmarks", mcpObject{"query": "(unclosed"}); !strings.HasPrefix(got, "query: ") {
		t.Errorf("a broken query is refused with %q", got)
	}
}

func TestArgumentsOfAnotherTypeAreRefused(t *testing.T) {
	client := tests.New(t)

	for _, c := range []struct {
		tool      string
		arguments any
		want      string
	}{
		{"search_bookmarks", mcpObject{"query": 5}, "The query field must be a string."},
		{"search_bookmarks", mcpObject{"query": "a", "limit": "2"}, "The limit field must be an integer."},
		{"search_bookmarks", mcpObject{"query": "a", "offset": 1.5}, "The offset field must be an integer."},
		{"search_bookmarks", []any{"a"}, "The arguments must be an object."},
		{"read_bookmark", mcpObject{"id": "1"}, "The id field must be an integer."},
		{"read_bookmark", mcpObject{"id": 1, "max_chars": true}, "The max_chars field must be an integer."},
		{"add_bookmark", mcpObject{"url": 5}, "The url field must be a string."},
		{"add_bookmark", mcpObject{"url": "https://example.com", "tags": "rust"}, "The tags field must be a list."},
		{"add_bookmark", mcpObject{"url": "https://example.com", "tags": []any{"rust", 5}}, "The tags.1 field must be a string."},
		{"add_bookmark", mcpObject{"url": "https://example.com", "unread": "yes"}, "The unread field must be true or false."},
	} {
		answer := mcpRPC(t, client, "tools/call", mcpObject{"name": c.tool, "arguments": c.arguments})
		result, _ := answer["result"].(mcpObject)
		if result["isError"] != true {
			t.Fatalf("%s with %v answered %v", c.tool, c.arguments, answer)
		}
		if got := mcpText(t, result); got != "Invalid arguments: "+c.want {
			t.Errorf("%s with %v is refused with %q", c.tool, c.arguments, got)
		}
	}
	client.AssertDatabaseCount("bookmarks", 0)
}

func TestArgumentsAToolDoesNotKnowAreIgnored(t *testing.T) {
	client := tests.New(t)
	mcpBookmark(t, client, "https://example.com/a", "A", "rust")

	found := mcpCall(t, client, "search_bookmarks", mcpObject{"query": "#rust", "Limit": "ten", "order": "newest"})
	if found["total"] != float64(1) {
		t.Errorf("found %v", found)
	}
	// It has no arguments, so it does not look at what it is sent.
	answer := mcpRPC(t, client, "tools/call", mcpObject{"name": "list_tags", "arguments": []any{}})
	if result, _ := answer["result"].(mcpObject); result["isError"] != false {
		t.Errorf("list_tags answered %v", answer)
	}
}

func TestArgumentsThatAreLeftOutHaveDefaults(t *testing.T) {
	client := tests.New(t)
	for n := 1; n <= 12; n++ {
		mcpBookmark(t, client, fmt.Sprintf("https://example.com/%d", n), fmt.Sprintf("Page %d", n))
	}

	// The schema asks for a query; a call without one has always listed everything.
	for _, arguments := range []mcpObject{{}, {"query": nil, "limit": nil, "offset": nil}, {"query": "", "limit": 0}} {
		all := mcpCall(t, client, "search_bookmarks", arguments)
		if all["total"] != float64(12) || len(all["results"].([]any)) != 10 || all["next_offset"] != float64(10) {
			t.Errorf("%v finds %v", arguments, all)
		}
	}
}

func TestABookmarkIsReadAsMarkdownInPages(t *testing.T) {
	client := tests.New(t)
	saved := mcpBookmark(t, client, "https://example.com/article", "An article", "reading")
	mcpWithReaderText(t, client, saved)

	whole := mcpCall(t, client, "read_bookmark", mcpObject{"id": saved.ID, "max_chars": 30000})
	if whole["id"] != float64(saved.ID) || whole["url"] != "https://example.com/article" || whole["reader_status"] != "ok" {
		t.Errorf("read %v", whole)
	}
	if !reflect.DeepEqual(whole["tags"], []any{"reading"}) {
		t.Errorf("the tags are %v", whole["tags"])
	}
	wholeText := whole["reader_text"].(mcpObject)
	text := wholeText["markdown"].(string)
	if strings.Contains(text, "<html") || strings.Contains(text, "<p>") {
		t.Errorf("markdown, never the archive's HTML: %q", text)
	}
	if words, _ := wholeText["word_count"].(float64); words <= 0 {
		t.Errorf("the word count is %v", wholeText["word_count"])
	}

	offset, joined := 0.0, ""
	for {
		page := mcpCall(t, client, "read_bookmark", mcpObject{"id": saved.ID, "offset": offset, "max_chars": 600})
		reader := page["reader_text"].(mcpObject)
		if reader["offset"] != offset || reader["total_chars"] != wholeText["total_chars"] {
			t.Fatalf("the page at %v is %v", offset, reader)
		}
		joined += reader["markdown"].(string)

		next, more := reader["next_offset"].(float64)
		if !more {
			break
		}
		offset = next
	}
	if joined != text {
		t.Errorf("the pages add up to %q, want %q", joined, text)
	}
}

func TestABookmarkWithoutTextIsReadWithoutIt(t *testing.T) {
	client := tests.New(t)
	saved := mcpBookmark(t, client, "https://example.com/plain", "Plain")

	read := mcpCall(t, client, "read_bookmark", mcpObject{"id": saved.ID})

	if text, sent := read["reader_text"]; read["title"] != "Plain" || read["reader_status"] != "none" || !sent || text != nil {
		t.Errorf("read %v", read)
	}

	if got := mcpRefusal(t, client, "read_bookmark", mcpObject{"id": saved.ID + 999}); got != "Bookmark not found" {
		t.Errorf("a missing bookmark is refused with %q", got)
	}
	tooLong := mcpRefusal(t, client, "read_bookmark", mcpObject{"id": saved.ID, "max_chars": 30001})
	if tooLong != "Invalid arguments: The max_chars field must be between 0 and 30000." {
		t.Errorf("a page that is too long is refused with %q", tooLong)
	}
	for _, arguments := range []mcpObject{{}, {"id": nil}} {
		if got := mcpRefusal(t, client, "read_bookmark", arguments); got != "Invalid arguments: The id field is required." {
			t.Errorf("%v is refused with %q", arguments, got)
		}
	}
	if got := mcpRefusal(t, client, "read_bookmark", mcpObject{"id": 0}); got != "Bookmark not found" {
		t.Errorf("an id no bookmark has is refused with %q", got)
	}
}

func TestReadingPastTheEndIsRefused(t *testing.T) {
	client := tests.New(t)
	saved := mcpBookmark(t, client, "https://example.com/article", "An article")
	mcpWithReaderText(t, client, saved)

	got := mcpRefusal(t, client, "read_bookmark", mcpObject{"id": saved.ID, "offset": 10_000_000})

	if got != "offset: is past the end of the text" {
		t.Errorf("refused with %q", got)
	}
}

func TestTagsAreListedWithTheirCounts(t *testing.T) {
	client := tests.New(t)

	if none := mcpCall(t, client, "list_tags", mcpObject{}); !reflect.DeepEqual(none, mcpObject{"tags": []any{}}) {
		t.Errorf("without tags it lists %v", none)
	}

	mcpBookmark(t, client, "https://example.com/a", "A", "rust", "web")
	mcpBookmark(t, client, "https://example.com/b", "B", "rust")

	listed := mcpCall(t, client, "list_tags", mcpObject{})
	want := mcpObject{"tags": []any{
		mcpObject{"name": "rust", "count": float64(2)},
		mcpObject{"name": "web", "count": float64(1)},
	}}
	if !reflect.DeepEqual(listed, want) {
		t.Errorf("listed %v, want %v", listed, want)
	}
}

func TestAddingALinkSavesItLikeAnyOtherSave(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)

	added := mcpCall(t, client, "add_bookmark", mcpObject{
		"url":    "https://example.com/new",
		"title":  "New",
		"tags":   []string{"Rust"},
		"notes":  "From an agent",
		"unread": true,
	})

	if added["created"] != true || added["url"] != "https://example.com/new" {
		t.Errorf("added %v", added)
	}
	bookmark, err := model.Query[models.Bookmark]().With("tags").Find(client.Context(), int64(added["id"].(float64)))
	if err != nil {
		t.Fatal(err)
	}
	if bookmark.Title != "New" || bookmark.Notes != "From an agent" || !bookmark.Unread {
		t.Errorf("saved %+v", bookmark)
	}
	if names := bookmark.TagNames(); !slices.Equal(names, []string{"rust"}) {
		t.Errorf("the tags are %v", names)
	}
	queued.AssertPushedTimes[jobs.FetchMetadata](1)
	queued.AssertPushedTimes[jobs.CapturePage](1)
	if found := mcpCall(t, client, "search_bookmarks", mcpObject{"query": "agent"}); found["total"] != float64(1) {
		t.Errorf("searching for it finds %v", found["total"])
	}
}

func TestAddingASavedLinkOnlyAddsTags(t *testing.T) {
	client := tests.New(t)
	saved := mcpBookmark(t, client, "https://example.com/kept", "Mine", "mine")

	added := mcpCall(t, client, "add_bookmark", mcpObject{
		"url":    "https://EXAMPLE.com/kept/",
		"title":  "Theirs",
		"tags":   []string{"extra"},
		"notes":  "Theirs",
		"unread": true,
	})

	want := mcpObject{"id": float64(saved.ID), "created": false, "url": "https://example.com/kept"}
	if !reflect.DeepEqual(added, want) {
		t.Errorf("added %v, want %v", added, want)
	}
	bookmark, err := model.Query[models.Bookmark]().With("tags").Find(client.Context(), saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bookmark.Title != "Mine" || bookmark.Notes != "" || bookmark.Unread {
		t.Errorf("the bookmark is now %+v", bookmark)
	}
	if names := bookmark.TagNames(); !slices.Equal(names, []string{"extra", "mine"}) {
		t.Errorf("the tags are %v", names)
	}
}

func TestAddingWhatIsNotALinkIsRefused(t *testing.T) {
	client := tests.New(t)

	for _, url := range []string{"example.com", "javascript:alert(1)", "ftp://example.com/file"} {
		got := mcpRefusal(t, client, "add_bookmark", mcpObject{"url": url})
		if got != "Invalid arguments: The url field must be an http or https URL." {
			t.Errorf("%q is refused with %q", url, got)
		}
	}
	for _, arguments := range []mcpObject{{}, {"url": ""}, {"url": nil}, {"title": "No link"}} {
		if got := mcpRefusal(t, client, "add_bookmark", arguments); got != "Invalid arguments: The url field is required." {
			t.Errorf("%v is refused with %q", arguments, got)
		}
	}
	tooLong := "https://example.com/" + strings.Repeat("a", 2048)
	if got := mcpRefusal(t, client, "add_bookmark", mcpObject{"url": tooLong}); !strings.Contains(got, "url") {
		t.Errorf("a URL that is too long is refused with %q", got)
	}
	client.AssertDatabaseCount("bookmarks", 0)
}

func TestOnlyTheAllowedHostsAreAnswered(t *testing.T) {
	client := tests.New(t)

	for _, host := range []string{"localhost", "127.0.0.1:8080", "[::1]:8080", "LOCALHOST:3000"} {
		mcpPingAt(client, host, noOrigin).AssertOK()
	}
	for _, host := range []string{"bookmarks.example.com", "evil.example.net", "localhost.example.net"} {
		mcpPingAt(client, host, noOrigin).AssertForbidden()
	}
}

func TestMoreHostsCanBeAllowed(t *testing.T) {
	client := mcpOnAnotherHost(t)

	for _, host := range []string{"bookmarks.example.com", "BOOKMARKS.example.com:443", "[2001:db8::1]:8080", "localhost"} {
		mcpPingAt(client, host, noOrigin).AssertOK()
	}
	mcpPingAt(client, "other.example.com", noOrigin).AssertForbidden()
}

func TestAPageOfAnotherSiteIsNotAnswered(t *testing.T) {
	client := tests.New(t)

	// The scheme may differ behind a proxy that ends TLS.
	for _, origin := range []string{"http://localhost:8080", "https://localhost:8080", "http://LOCALHOST:8080"} {
		mcpPingAt(client, "localhost:8080", origin).AssertOK()
	}
	for _, origin := range []string{
		"https://evil.example.net",
		"http://localhost:9999",
		"http://localhost",
		"null",
		"",
		"http://localhost:8080/path",
	} {
		mcpPingAt(client, "localhost:8080", origin).AssertForbidden()
	}
}

func TestNoTokenIsNeededButOneThatIsSentMustBeReal(t *testing.T) {
	client := tests.New(t)
	token, err := actions.CreateToken(client.Context(), "agent")
	if err != nil {
		t.Fatal(err)
	}

	client.PostJSON(mcpURL, mcpPing).AssertOK().AssertHeader("Cache-Control", "no-store")
	client.WithToken(token.Plaintext).PostJSON(mcpURL, mcpPing).AssertOK()
	client.WithToken("bk_not-a-token").PostJSON(mcpURL, mcpPing).AssertUnauthorized()
	// A proxy's own credentials are not a token...
	client.WithHeader("Authorization", "Basic dXNlcjpwYXNz").PostJSON(mcpURL, mcpPing).AssertOK()
}

func TestOnlyPostIsServedByMCP(t *testing.T) {
	tests.New(t).Get(mcpURL).AssertMethodNotAllowed()
}
