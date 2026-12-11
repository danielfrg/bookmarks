package health

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"
)

// Ready reports whether the app can answer requests: the database must.
func Ready(r *web.Request) *web.Response {
	res := web.Text("ok\n")
	if _, err := db.SelectOne[int](r, "SELECT 1"); err != nil {
		res = web.Text("Database unavailable").WithStatus(http.StatusServiceUnavailable)
	}

	return res.WithHeader("Cache-Control", "no-store")
}
