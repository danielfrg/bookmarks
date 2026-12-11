// Package guard holds the middleware that decides who may call the API and the MCP endpoint.
package guard

import (
	"net/http"
	"strings"

	"go.laravel.com/web"

	"app/actions"
	"app/services"
)

// RequireAPIToken makes every /api request carry a current API token, as Authorization: Bearer
// <token> or Token <token>. Any other scheme (such as a proxy's Basic) is not a token.
type RequireAPIToken struct{}

func (RequireAPIToken) Handle(r *web.Request, next web.Next) *web.Response {
	token, presented := presentedToken(r)
	if !presented {
		return web.Abortf(http.StatusUnauthorized, "An API token is required.")
	}

	verified, err := actions.VerifyToken(r, token)
	if err != nil {
		return web.Fail(err)
	}
	if verified == nil {
		return web.Abortf(http.StatusUnauthorized, "The API token is not valid.")
	}

	return next(r)
}

// ProtectMCP guards /mcp, which needs no token: it only answers on the hosts it is meant to be
// reached at, never to a web page of another site, and a token that is sent anyway must be a real one.
type ProtectMCP struct{}

func (ProtectMCP) Handle(r *web.Request, next web.Next) *web.Response {
	if !services.From(r).Bookmarks.AllowsMCPHost(r.Hostname()) {
		return web.Abortf(http.StatusForbidden, "The MCP host is not allowed.")
	}
	if origins := r.Header.Values("Origin"); len(origins) > 0 && !sameAuthority(origins[0], r.Root()) {
		return web.Abortf(http.StatusForbidden, "The MCP origin is not allowed.")
	}

	if token, presented := presentedToken(r); presented {
		verified, err := actions.VerifyToken(r, token)
		if err != nil {
			return web.Fail(err)
		}
		if verified == nil {
			return web.Abortf(http.StatusUnauthorized, "The API token is not valid.")
		}
	}

	return next(r).WithHeader("Cache-Control", "no-store")
}

// sameAuthority reports whether two origins name the same host and port; the scheme may differ behind a proxy.
func sameAuthority(origin, other string) bool {
	authority := func(origin string) (string, bool) {
		scheme, rest, found := strings.Cut(origin, "://")
		if !found || (scheme != "http" && scheme != "https") {
			return "", false
		}

		return strings.ToLower(rest), true
	}

	first, ok := authority(origin)
	second, otherOK := authority(other)

	return ok && otherOK && first == second
}

func presentedToken(r *web.Request) (string, bool) {
	scheme, token, found := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
	if !found || (!strings.EqualFold(scheme, "bearer") && !strings.EqualFold(scheme, "token")) {
		return "", false
	}

	return strings.TrimSpace(token), true
}
