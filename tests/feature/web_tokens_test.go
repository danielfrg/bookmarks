package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/model"

	"app/actions"
	"app/models"
	"app/tests"
)

func TestTheAPISectionListsTokensWithoutTheirSecrets(t *testing.T) {
	client := tests.New(t)
	older := createdToken(t, client, "older")
	client.Travel(time.Minute)
	newer := createdToken(t, client, "newer")

	client.Get("/settings/api").
		AssertOK().
		AssertInertia("Settings/Show").
		AssertProp("section", "api").
		AssertInertiaMatches(propCount("tokens", 2)).
		AssertProp("tokens.0.id", newer.Token.ID).
		AssertProp("tokens.0.name", "newer").
		AssertProp("tokens.0.prefix", newer.Token.Prefix).
		AssertProp("tokens.0.last_used_at", nil).
		AssertInertiaMatches(propPresent("tokens.0.created_at")).
		AssertPropMissing("tokens.0.token_hash").
		AssertPropMissing("tokens.0.token").
		AssertProp("tokens.1.id", older.Token.ID).
		AssertFlashMissing("created_token")
}

func TestOtherSectionsCarryNoTokens(t *testing.T) {
	client := tests.New(t)
	createdToken(t, client, "client")

	client.Get("/settings/general").AssertPropMissing("tokens")
}

func TestCreatingATokenShowsItOnce(t *testing.T) {
	client := tests.New(t)

	response := client.From("/settings/api").
		Post("/tokens", url.Values{"name": {"  Chrome extension  "}}).
		AssertOK()

	token, err := model.Query[models.APIToken]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, "the name", token.Name, "Chrome extension")

	response.AssertInertia("Settings/Show").
		AssertProp("section", "api").
		AssertInertiaMatches(propCount("tokens", 1)).
		AssertPropMissing("tokens.0.token").
		AssertFlash("created_token.name", "Chrome extension")
	if response.Flash[string]("created_token.token") == "" {
		t.Error("the token is not flashed to the page")
	}
}

func TestTheShownTokenWorksAndIsNotShownAgain(t *testing.T) {
	client := tests.New(t)

	after := client.From("/settings/api").
		Post("/tokens", url.Values{"name": {"script"}}).
		AssertRedirect("/settings/api")

	plaintext := after.Flash[string]("created_token.token")
	if !strings.HasPrefix(plaintext, "bk_") {
		t.Errorf("the flashed token is %q, want one starting with bk_", plaintext)
	}
	verified, err := actions.VerifyToken(client.Context(), plaintext)
	if err != nil {
		t.Fatal(err)
	}
	if verified == nil {
		t.Error("the flashed token does not verify")
	}

	client.Get("/settings/api").AssertFlashMissing("created_token")
}

func TestATokenNeedsAName(t *testing.T) {
	client := tests.New(t)

	for _, name := range []string{"", "   ", strings.Repeat("a", 101)} {
		client.From("/settings/api").
			Post("/tokens", url.Values{"name": {name}}).
			AssertRedirectBackWithErrors("name")
	}
	client.From("/settings/api").
		Post("/tokens", url.Values{"name": {strings.Repeat("a", 100)}}).
		AssertRedirect("/settings/api").
		AssertValid()

	client.AssertDatabaseCount("api_tokens", 1)
}

func TestTokensMayShareAName(t *testing.T) {
	client := tests.New(t)

	for range 2 {
		client.From("/settings/api").
			Post("/tokens", url.Values{"name": {"same"}}).
			AssertRedirect("/settings/api")
	}

	tokens := client.Get("/settings/api").
		AssertInertiaMatches(propCount("tokens", 2)).
		Prop[[]map[string]any]("tokens")
	if len(tokens) == 2 && (tokens[0]["id"] == tokens[1]["id"] || tokens[0]["prefix"] == tokens[1]["prefix"]) {
		t.Errorf("the tokens are not told apart: %v", tokens)
	}
}

func TestRevokingRemovesTheTokenAndItsAccess(t *testing.T) {
	client := tests.New(t)
	created := createdToken(t, client, "gone")
	client.WithToken(created.Plaintext).GetJSON("/api/tags").AssertOK()

	client.From("/settings/api").
		Delete(fmt.Sprintf("/tokens/%d", created.Token.ID)).
		AssertRedirect("/settings/api")

	client.AssertDatabaseCount("api_tokens", 0)
	client.WithToken(created.Plaintext).GetJSON("/api/tags").AssertUnauthorized()
	client.Delete("/tokens/999").AssertNotFound()
}
