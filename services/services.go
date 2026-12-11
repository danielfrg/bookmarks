package services

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/services/fetch"
)

type Services struct {
	Bookmarks Bookmarks
	// Fetches pages; it only connects to public addresses.
	Fetcher *fetch.Fetcher
}

// Bookmarks is the app's own settings.
type Bookmarks struct {
	// Where archives, favicons and preview images are kept.
	DataDir string
	// The largest archive accepted, uncompressed, in megabytes.
	MaxUploadMB int
	// Favicon URL template containing {url}; empty turns favicons off.
	FaviconProvider string
	// Lets the server fetch private and loopback addresses. Off outside development.
	AllowPrivateFetch bool
	// Other hostnames the app is reached at besides the one in APP_URL. MCP does not answer on them.
	TrustedHosts []string
	// Hostnames the MCP endpoint answers to besides localhost.
	MCPAllowedHosts []string
}

const defaultFaviconProvider = "https://t1.gstatic.com/faviconV2?client=SOCIAL&type=FAVICON&fallback_opts=TYPE,SIZE,URL&url={url}&size=32"

func New(env *config.Env, app *laravel.App) Services {
	bookmarks := BookmarksFromEnv(env, app.Config().App.BasePath)

	return Services{
		Bookmarks: bookmarks,
		Fetcher:   fetch.New(bookmarks.AllowPrivateFetch),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

func BookmarksFromEnv(env *config.Env, basePath string) Bookmarks {
	dataDir := env.String("BOOKMARKS_DATA_DIR", "storage/app/data")
	if !filepath.IsAbs(dataDir) {
		dataDir = filepath.Join(basePath, dataDir)
	}

	return Bookmarks{
		DataDir:           dataDir,
		MaxUploadMB:       env.Int("BOOKMARKS_MAX_UPLOAD_MB", 100),
		FaviconProvider:   env.String("BOOKMARKS_FAVICON_PROVIDER", defaultFaviconProvider),
		AllowPrivateFetch: env.Bool("BOOKMARKS_ALLOW_PRIVATE_FETCH", false),
		TrustedHosts:      hosts(env.List("BOOKMARKS_TRUSTED_HOSTS")),
		MCPAllowedHosts:   hosts(env.List("BOOKMARKS_MCP_ALLOWED_HOSTS")),
	}
}

// AllowsMCPHost reports whether the MCP endpoint answers a request made to host.
func (b Bookmarks) AllowsMCPHost(host string) bool {
	plain := func(host string) string {
		return strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	}
	host = plain(host)

	if slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, host) {
		return true
	}

	return slices.ContainsFunc(b.MCPAllowedHosts, func(allowed string) bool {
		return plain(allowed) == host
	})
}

func (b Bookmarks) ArchivesDir() string {
	return filepath.Join(b.DataDir, "archives")
}

func (b Bookmarks) FaviconsDir() string {
	return filepath.Join(b.DataDir, "favicons")
}

func (b Bookmarks) PreviewsDir() string {
	return filepath.Join(b.DataDir, "previews")
}

func (b Bookmarks) MaxUploadBytes() int64 {
	return int64(b.MaxUploadMB) * 1024 * 1024
}

func hosts(list []string) []string {
	hosts := []string{}
	for _, host := range list {
		if host = strings.ToLower(strings.TrimSpace(host)); host != "" {
			hosts = append(hosts, host)
		}
	}

	return hosts
}
