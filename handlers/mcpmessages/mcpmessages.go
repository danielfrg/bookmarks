package mcpmessages

import (
	"io"
	"net/http"

	"go.laravel.com/web"

	"app/mcp"
)

// Store takes one JSON-RPC message and returns its answer. A notification has no answer.
func Store(r *web.Request) *web.Response {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}

	answer, answered := mcp.Handle(r, body)
	if !answered {
		return web.NoContent().WithStatus(http.StatusAccepted)
	}

	return web.JSON(answer)
}
