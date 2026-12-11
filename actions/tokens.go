package actions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"app/models"
)

const (
	tokenMarker       = "bk_"
	tokenSecretLength = 43
	tokenPrefixLength = 8
)

type CreatedToken struct {
	Token models.APIToken
	// The full token. It exists only here: the database keeps its hash.
	Plaintext string
}

func CreateToken(ctx context.Context, name string) (CreatedToken, error) {
	secret := str.Random(tokenSecretLength)
	plaintext := tokenMarker + secret

	token := models.APIToken{
		Name:      name,
		TokenHash: hashToken(plaintext),
		Prefix:    secret[:tokenPrefixLength],
		CreatedAt: date.Now(ctx),
	}
	if err := model.Create(ctx, &token); err != nil {
		return CreatedToken{}, err
	}

	return CreatedToken{Token: token, Plaintext: plaintext}, nil
}

// VerifyToken finds the token plaintext belongs to, if it is current; nil when it is not one.
// Records its use, at most once a minute.
func VerifyToken(ctx context.Context, plaintext string) (*models.APIToken, error) {
	if plaintext == "" {
		return nil, nil
	}

	token, err := model.Query[models.APIToken]().WhereEq("token_hash", hashToken(plaintext)).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	now := date.Now(ctx)
	if token.LastUsedAt == nil || !token.LastUsedAt.After(now.Add(-time.Minute)) {
		if err := model.Update(ctx, &token, db.Values{"last_used_at": now}); err != nil {
			return nil, err
		}
	}

	return &token, nil
}

func hashToken(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))

	return hex.EncodeToString(sum[:])
}
