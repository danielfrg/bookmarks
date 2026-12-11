package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/actions"
	"app/bootstrap"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":   "testing",
			"APP_DEBUG": "true",
			// Files written by a test; never the development data directory.
			"BOOKMARKS_DATA_DIR":   t.TempDir(),
			"BROADCAST_CONNECTION": "discard",
			"CACHE_STORE":          "memory",
			"DATABASE_URL":         "sqlite::memory:",
			"FEATURE_STORE":        "memory",
			"INERTIA_SSR":          "false",
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			// Saving a bookmark queues fetches of its page; tests run a job on purpose.
			"QUEUE_CONNECTION": "discard",
			"SEARCH_ENGINE":    "database",
			"SESSION_DRIVER":   "memory",
			"SMS_SENDER":       "log",
			"WORKFLOW_STORE":   "memory",
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}

// API returns a client of the JSON API: every request it makes carries a valid API token.
func API(t testing.TB, client *laraveltest.Client) *laraveltest.Client {
	t.Helper()

	created, err := actions.CreateToken(client.Context(), "tests")
	if err != nil {
		t.Fatal(err)
	}

	return client.WithToken(created.Plaintext)
}
