package feature_test

import (
	"testing"

	"go.laravel.com/model"

	"app/actions"
	"app/tests"
)

func TestTheAPINeedsAToken(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/bookmarks").
		AssertUnauthorized().
		AssertJSON(object{"message": "An API token is required."})
	client.GetJSON("/api/tags").AssertUnauthorized()
	client.GetJSON("/api/bookmarks/check?url=https://example.com").AssertUnauthorized()
	client.PostJSON("/api/bookmarks", object{"url": "https://example.com/a"}).AssertUnauthorized()
	client.DeleteJSON("/api/bookmarks/1").AssertUnauthorized()

	client.AssertDatabaseCount("bookmarks", 0)
}

func TestBearerAndTokenSchemesAreAccepted(t *testing.T) {
	client := tests.New(t)
	token := apiToken(t, client, "client").Plaintext

	for _, scheme := range []string{"Bearer", "bearer", "BEARER", "Token", "token"} {
		client.WithHeader("Authorization", scheme+" "+token).GetJSON("/api/tags").AssertOK()
	}
	client.WithHeader("Authorization", "  Bearer   "+token+"  ").GetJSON("/api/tags").AssertOK()
	client.WithHeader("Authorization", "Bearer "+token).
		WithHeader("Origin", "chrome-extension://abc").
		PostJSON("/api/bookmarks?capture=none", object{"url": "https://example.com/a"}).
		AssertCreated()
}

func TestBadTokensAreRejected(t *testing.T) {
	client := tests.New(t)
	token := apiToken(t, client, "client").Plaintext

	bad := []string{
		"Bearer nope",
		"Bearer ",
		"Bearer",
		"Basic " + token,
		"Basic xyz",
		token,
		"Bearer " + token + "x",
	}
	for _, header := range bad {
		client.WithHeader("Authorization", header).GetJSON("/api/tags").AssertUnauthorized()
		client.WithHeader("Authorization", header).
			PostJSON("/api/bookmarks", object{"url": "https://example.com/a"}).
			AssertUnauthorized()
	}
	client.WithToken("nope").GetJSON("/api/tags").
		AssertJSON(object{"message": "The API token is not valid."})

	client.AssertDatabaseCount("bookmarks", 0)
}

func TestARevokedTokenStopsWorking(t *testing.T) {
	client := tests.New(t)
	created := apiToken(t, client, "gone")
	client.WithToken(created.Plaintext).GetJSON("/api/tags").AssertOK()

	if err := model.Delete(client.Context(), &created.Token); err != nil {
		t.Fatal(err)
	}

	client.WithToken(created.Plaintext).GetJSON("/api/tags").AssertUnauthorized()
}

func TestUsingATokenRecordsWhen(t *testing.T) {
	client := tests.New(t)
	created := apiToken(t, client, "client")

	client.WithToken(created.Plaintext).GetJSON("/api/tags").AssertOK()

	verified, err := actions.VerifyToken(client.Context(), created.Plaintext)
	if err != nil {
		t.Fatal(err)
	}
	if verified == nil || verified.LastUsedAt == nil {
		t.Errorf("the token's last use is not recorded: %+v", verified)
	}
}

func TestUnknownAPIPaths(t *testing.T) {
	_, api := newAPI(t)

	api.GetJSON("/api/nope").AssertNotFound()
	api.GetJSON("/api/tokens").AssertNotFound()
	api.PostJSON("/api/tokens", object{"name": "x"}).AssertNotFound()
}

func TestTheWebUIAndHealthChecksNeedNoToken(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK()
	client.Get("/tags").AssertOK()
	client.Get("/healthz").AssertOK()
	client.Get("/readyz").AssertOK()
}
