package feature_test

import (
	"testing"

	"app/tests"
)

func TestHealthzReportsTheAppIsUp(t *testing.T) {
	tests.New(t).Get("/healthz").AssertOK()
}

func TestReadyzChecksTheDatabase(t *testing.T) {
	tests.New(t).Get("/readyz").
		AssertOK().
		AssertSee("ok").
		AssertHeader("Cache-Control", "no-store")
}

func TestHealthChecksDoNotStartASession(t *testing.T) {
	client := tests.New(t)

	client.Get("/healthz").AssertHeaderMissing("Set-Cookie")
	client.Get("/readyz").AssertHeaderMissing("Set-Cookie")
}

func TestResponsesKeepTheReferrerFromOtherSites(t *testing.T) {
	client := tests.New(t)

	client.Get("/readyz").AssertHeader("Referrer-Policy", "same-origin")
	client.Get("/missing").AssertHeader("Referrer-Policy", "same-origin")
}
