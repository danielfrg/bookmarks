package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestEverySectionGetsTheSettings(t *testing.T) {
	client := tests.New(t)

	for _, section := range []string{"general", "metadata", "auto-tagging", "import-export", "api"} {
		client.Get("/settings/"+section).
			AssertOK().
			AssertInertia("Settings/Show").
			AssertProp("section", section).
			AssertProp("settings.items_per_page", 30).
			AssertProp("settings.default_unread", false).
			AssertProp("settings.favicons_enabled", true).
			AssertProp("settings.auto_tag_rules", "")
	}
}

func TestSavingASettingReturnsToItsSection(t *testing.T) {
	client := tests.New(t)

	client.Patch("/settings/metadata", url.Values{"previews_enabled": {"false"}}).
		AssertRedirect("/settings/metadata")
	client.Patch("/settings/auto-tagging", url.Values{"auto_tag_rules": {"example.com news"}}).
		AssertRedirect("/settings/auto-tagging")

	settings, err := models.CurrentSettings(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, "previews", settings.PreviewsEnabled, false)
	wantEqual(t, "favicons", settings.FaviconsEnabled, true)
	wantEqual(t, "the auto-tagging rules", settings.AutoTagRules, "example.com news")
}

func TestAnInvalidSettingIsAnErrorOnItsField(t *testing.T) {
	client := tests.New(t)

	client.From("/settings/general").
		Patch("/settings/general", url.Values{"items_per_page": {"500"}}).
		AssertRedirectBackWithErrors("items_per_page")
}

func TestTheListHasAsManyBookmarksPerPageAsTheSetting(t *testing.T) {
	client := tests.New(t)
	client.CreateMany(12, factories.Bookmark)
	rebuildSearch(t, client)
	client.Patch("/settings/general", url.Values{"items_per_page": {"10"}})

	client.Get("/").
		AssertProp("page_size", 10).
		AssertProp("total", 12).
		AssertInertiaMatches(propCount("bookmarks", 10))
	client.Get("/?page=2").AssertInertiaMatches(propCount("bookmarks", 2))
}

func TestTheAddFormStartsFromTheSettings(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("example.com/*", httpclienttest.Text("<title>Page</title>"))
	client.Patch("/settings/general", url.Values{"default_unread": {"true"}})
	client.Patch("/settings/auto-tagging", url.Values{"auto_tag_rules": {"example.com news"}})

	client.Get("/?new=1&url=https://example.com/a").
		AssertProp("draft.default_unread", true).
		AssertProp("draft.auto_tags", []string{"news"})
}

func TestAnImportReportsWhatItDid(t *testing.T) {
	client := tests.New(t)
	file := `<DL><DT><A HREF="https://example.com/a">One</A><DT><A HREF="ftp://example.com/b">Two</A></DL>`

	client.Upload("/import/netscape", nil, webtest.File{Field: "file", Name: "bookmarks.html", Content: []byte(file)}).
		AssertOK().
		AssertInertia("Settings/Show").
		AssertProp("section", "import-export").
		AssertFlash("imported", map[string]any{"created": 1, "updated": 0, "skipped": 1})
	client.AssertDatabaseCount("bookmarks", 1)
}

func TestTheExportIsADownload(t *testing.T) {
	client := tests.New(t)
	client.CreateMany(2, factories.Bookmark)

	export := client.Get("/export/netscape")

	export.AssertOK().AssertHeader("Content-Disposition", `attachment; filename="bookmarks.html"`)
	wantEqual(t, "the number of exported bookmarks", strings.Count(export.Body, "<DT><A HREF="), 2)
}
