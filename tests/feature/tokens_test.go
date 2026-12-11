package feature_test

import (
	"encoding/json/v2"
	"strings"
	"testing"
	"time"

	"go.laravel.com/model"

	"app/actions"
	"app/models"
	"app/tests"
)

func isASCIIAlphanumeric(text string) bool {
	return !strings.ContainsFunc(text, func(c rune) bool {
		return (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z')
	})
}

func TestACreatedTokenVerifies(t *testing.T) {
	client := tests.New(t)

	created, err := actions.CreateToken(client.Context(), "Chrome extension")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(created.Plaintext, "bk_") || len(created.Plaintext) != 3+43 {
		t.Errorf("the token is %q", created.Plaintext)
	}
	if !isASCIIAlphanumeric(created.Plaintext[3:]) {
		t.Errorf("the secret of %q is not alphanumeric", created.Plaintext)
	}
	if created.Token.Name != "Chrome extension" {
		t.Errorf("the name is %q", created.Token.Name)
	}
	if created.Token.Prefix != created.Plaintext[3:11] {
		t.Errorf("the prefix is %q, of %q", created.Token.Prefix, created.Plaintext)
	}
	if created.Token.LastUsedAt != nil {
		t.Errorf("a new token was used at %v", created.Token.LastUsedAt)
	}

	verified, err := actions.VerifyToken(client.Context(), created.Plaintext)
	if err != nil {
		t.Fatal(err)
	}
	if verified == nil || verified.ID != created.Token.ID {
		t.Errorf("verified %+v, want token %d", verified, created.Token.ID)
	}

	client.AssertDatabaseCount("api_tokens", 1)
}

func TestOnlyTheHashIsStored(t *testing.T) {
	client := tests.New(t)

	created, err := actions.CreateToken(client.Context(), "script")
	if err != nil {
		t.Fatal(err)
	}

	hash := created.Token.TokenHash
	if len(hash) != 64 || hash == created.Plaintext || strings.Contains(hash, created.Plaintext[3:]) {
		t.Errorf("the stored hash is %q, of %q", hash, created.Plaintext)
	}
	encoded, err := json.Marshal(created.Token)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "token_hash") || strings.Contains(string(encoded), hash) {
		t.Errorf("the hash is in the JSON: %s", encoded)
	}
}

func TestTokensAreUnique(t *testing.T) {
	client := tests.New(t)

	first, err := actions.CreateToken(client.Context(), "same")
	if err != nil {
		t.Fatal(err)
	}
	second, err := actions.CreateToken(client.Context(), "same")
	if err != nil {
		t.Fatal(err)
	}

	if first.Plaintext == second.Plaintext || first.Token.ID == second.Token.ID {
		t.Errorf("two tokens are the same: %+v and %+v", first, second)
	}
}

func TestUnknownEmptyAndDeletedTokensDoNotVerify(t *testing.T) {
	client := tests.New(t)
	created, err := actions.CreateToken(client.Context(), "gone")
	if err != nil {
		t.Fatal(err)
	}

	notATokenOf := func(plaintext string) {
		t.Helper()

		verified, err := actions.VerifyToken(client.Context(), plaintext)
		if err != nil {
			t.Fatal(err)
		}
		if verified != nil {
			t.Errorf("%q verified as token %d", plaintext, verified.ID)
		}
	}

	notATokenOf("nope")
	notATokenOf("")
	notATokenOf(created.Plaintext[:20])
	notATokenOf(strings.ToUpper(created.Plaintext))

	if err := model.Delete(client.Context(), &created.Token); err != nil {
		t.Fatal(err)
	}
	notATokenOf(created.Plaintext)
}

func TestUseIsRecordedAtMostOnceAMinute(t *testing.T) {
	client := tests.New(t)
	created, err := actions.CreateToken(client.Context(), "busy")
	if err != nil {
		t.Fatal(err)
	}

	lastUsed := func() *time.Time {
		t.Helper()

		verified, err := actions.VerifyToken(client.Context(), created.Plaintext)
		if err != nil {
			t.Fatal(err)
		}
		if verified == nil {
			t.Fatal("the token does not verify")
		}

		return verified.LastUsedAt
	}

	lastUsed()
	// As the database keeps it: to the microsecond.
	stored, err := model.Find[models.APIToken](client.Context(), created.Token.ID)
	if err != nil {
		t.Fatal(err)
	}
	first := stored.LastUsedAt
	if first == nil {
		t.Fatal("the first use was not recorded")
	}

	client.Travel(30 * time.Second)
	if soon := lastUsed(); soon == nil || !soon.Equal(*first) {
		t.Errorf("30 seconds later the use is %v, want %v", soon, first)
	}

	client.Travel(31 * time.Second)
	if later := lastUsed(); later == nil || !later.After(*first) {
		t.Errorf("61 seconds later the use is %v, want after %v", later, first)
	}
}
