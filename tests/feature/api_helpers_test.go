package feature_test

import (
	"bytes"
	"encoding/json/jsontext"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/services"
	"app/tests"
)

type object = map[string]any

// newAPI returns the app's client and a client of the JSON API, whose requests carry a valid token.
func newAPI(t *testing.T, with ...laraveltest.Option) (client, api *laraveltest.Client) {
	t.Helper()

	client = tests.New(t, with...)

	return client, tests.API(t, client)
}

// apiSave saves a bookmark through the API without capturing its page.
func apiSave(api *laraveltest.Client, body object) object {
	return api.PostJSON("/api/bookmarks?capture=none", body).JSON[object]()
}

func apiID(resource object) int64 {
	return int64(resource["id"].(float64))
}

func apiCount(api *laraveltest.Client, path string) int {
	return int(api.GetJSON(path).JSON[object]()["count"].(float64))
}

// apiResultIDs are the ids of a bookmark list's results, in order.
func apiResultIDs(api *laraveltest.Client, path string) []int64 {
	ids := []int64{}
	for _, result := range api.GetJSON(path).AssertOK().JSON[object]()["results"].([]any) {
		ids = append(ids, apiID(result.(object)))
	}

	return ids
}

// jsonKeys are the keys of a JSON object, in the order the response has them.
func jsonKeys(t *testing.T, res *webtest.Response) []string {
	t.Helper()

	decoder := jsontext.NewDecoder(bytes.NewReader([]byte(res.Body)))
	if token, err := decoder.ReadToken(); err != nil || token.Kind() != '{' {
		t.Fatalf("the body is not a JSON object: %s", res.Body)
	}

	keys := []string{}
	for decoder.PeekKind() != '}' {
		key, err := decoder.ReadToken()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, key.String())
		if err := decoder.SkipValue(); err != nil {
			t.Fatal(err)
		}
	}

	return keys
}

func assertKeys(t *testing.T, res *webtest.Response, want ...string) {
	t.Helper()

	if got := jsonKeys(t, res); !slices.Equal(got, want) {
		t.Errorf("the keys are %v, want %v", got, want)
	}
}

func assertEqual[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()

	if got != want {
		t.Errorf("%s is %v, want %v", what, got, want)
	}
}

func bookmarkPath(id int64) string {
	return fmt.Sprintf("/api/bookmarks/%d", id)
}

func apiToken(t *testing.T, client *laraveltest.Client, name string) actions.CreatedToken {
	t.Helper()

	created, err := actions.CreateToken(client.Context(), name)
	if err != nil {
		t.Fatal(err)
	}

	return created
}

// dataFile is the path of a file under the test's data directory.
func dataFile(client *laraveltest.Client, name ...string) string {
	return filepath.Join(append([]string{services.From(client.Context()).Bookmarks.DataDir}, name...)...)
}
