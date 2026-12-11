package feature_test

import (
	"net/http/httptest"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/tests"
)

func inProduction(t *testing.T, env map[string]string) *laraveltest.Client {
	t.Helper()

	return tests.New(t, laraveltest.Env(map[string]string{
		"APP_ENV":   "production",
		"APP_DEBUG": "false",
		"APP_URL":   "https://bookmarks.example.com",
	}), laraveltest.Env(env))
}

func getAt(client *laraveltest.Client, host, path string) *webtest.Response {
	request := httptest.NewRequest("GET", path, nil)
	request.Host = host

	return client.Do(request)
}

func TestInProductionOnlyTheTrustedHostsAreAnswered(t *testing.T) {
	client := inProduction(t, map[string]string{
		"BOOKMARKS_TRUSTED_HOSTS":     "Bookmarks.Example.net, 192.0.2.10",
		"BOOKMARKS_MCP_ALLOWED_HOSTS": "mcp.example.test, [2001:db8::1]",
	})

	for _, host := range []string{
		"bookmarks.example.com",
		"BOOKMARKS.example.com:443",
		"internal.bookmarks.example.com",
		"localhost",
		"localhost:8080",
		"127.0.0.1:8080",
		"[::1]:8080",
		"bookmarks.example.net",
		"192.0.2.10:8080",
		"mcp.example.test",
		"[2001:db8::1]:8080",
	} {
		if status := getAt(client, host, "/readyz").Status; status != 200 {
			t.Errorf("%s got %d, want 200", host, status)
		}
	}
	for _, host := range []string{
		"evil.example.net",
		"example.com",
		"notbookmarks.example.com.example.net",
		"sub.bookmarks.example.net",
		"sub.mcp.example.test",
		"192.0.2.11",
		"[2001:db8::2]",
	} {
		if status := getAt(client, host, "/readyz").Status; status != 400 {
			t.Errorf("%s got %d, want 400", host, status)
		}
	}
}

func TestTheHealthCheckIsAnsweredOnAnyHost(t *testing.T) {
	client := inProduction(t, nil)

	getAt(client, "192.0.2.20:8080", "/healthz").AssertOK()
	getAt(client, "192.0.2.20:8080", "/readyz").AssertBadRequest()
}

func TestInProductionOnlyTheMCPHostsOpenMCP(t *testing.T) {
	client := inProduction(t, map[string]string{
		"BOOKMARKS_TRUSTED_HOSTS":     "bookmarks.example.net",
		"BOOKMARKS_MCP_ALLOWED_HOSTS": "mcp.example.test",
	})

	for host, want := range map[string]int{
		"mcp.example.test":      200,
		"localhost:8080":        200,
		"[::1]:8080":            200,
		"bookmarks.example.com": 403,
		"bookmarks.example.net": 403,
		"evil.example.net":      400,
	} {
		if status := mcpPingAt(client, host, noOrigin).Status; status != want {
			t.Errorf("%s got %d, want %d", host, status, want)
		}
	}
}

func TestOutsideProductionAnyHostIsAnswered(t *testing.T) {
	getAt(tests.New(t), "anything.example.test", "/readyz").AssertOK()
}
