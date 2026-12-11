package feature_test

import (
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/queuetest"

	"app/jobs"
)

func TestSettingsStartWithTheDefaults(t *testing.T) {
	_, api := newAPI(t)

	api.GetJSON("/api/settings").AssertOK().AssertExactJSON(object{
		"default_unread":   false,
		"items_per_page":   30,
		"favicons_enabled": true,
		"previews_enabled": true,
		"wayback_enabled":  false,
		"auto_tag_rules":   "",
	})
}

func TestOnlyTheSettingsThatAreSentChange(t *testing.T) {
	client, api := newAPI(t)

	api.PatchJSON("/api/settings", object{"default_unread": true, "auto_tag_rules": "example.com news"}).
		AssertOK().
		AssertJSON(object{"default_unread": true, "favicons_enabled": true, "auto_tag_rules": "example.com news"})

	api.PatchJSON("/api/settings", object{"favicons_enabled": false, "items_per_page": 50}).AssertOK()

	api.GetJSON("/api/settings").AssertJSON(object{
		"default_unread":   true,
		"items_per_page":   50,
		"favicons_enabled": false,
		"auto_tag_rules":   "example.com news",
	})
	client.AssertDatabaseCount("settings", 1)
}

func TestTheRulesCanBeCleared(t *testing.T) {
	_, api := newAPI(t)
	api.PatchJSON("/api/settings", object{"auto_tag_rules": "example.com news"})

	api.PatchJSON("/api/settings", object{"auto_tag_rules": ""}).
		AssertJSON(object{"auto_tag_rules": ""})

	api.PatchJSON("/api/settings", object{"auto_tag_rules": "example.com news"})
	api.PatchJSON("/api/settings", object{"auto_tag_rules": nil, "default_unread": nil}).
		AssertJSON(object{"auto_tag_rules": "", "default_unread": false})
}

func TestItemsPerPageStaysBetweenTenAndAHundred(t *testing.T) {
	_, api := newAPI(t)

	for _, value := range []int{9, 101} {
		api.PatchJSON("/api/settings", object{"items_per_page": value}).
			AssertUnprocessable().
			AssertInvalid("items_per_page")
	}

	api.GetJSON("/api/settings").AssertJSON(object{"items_per_page": 30})
}

func TestANewBookmarkIsUnreadByDefaultWhenTheSettingIsOn(t *testing.T) {
	_, api := newAPI(t)
	api.PatchJSON("/api/settings", object{"default_unread": true})

	api.PostJSON("/api/bookmarks?capture=none", object{"url": "https://example.com/a"}).
		AssertJSON(object{"unread": true})
	api.PostJSON("/api/bookmarks?capture=none", object{"url": "https://example.com/b", "unread": false}).
		AssertJSON(object{"unread": false})

	// Saving it again is not adding it...
	api.PatchJSON("/api/settings", object{"default_unread": false})
	api.PostJSON("/api/bookmarks?capture=none", object{"url": "https://example.com/a", "title": "Again"}).
		AssertJSON(object{"unread": true})
}

func TestANewBookmarkGetsTheTagsOfMatchingRules(t *testing.T) {
	_, api := newAPI(t)
	api.PatchJSON("/api/settings", object{
		"auto_tag_rules": "example.com News\nexample.com/video video\nexample.net other",
	})

	api.PostJSON("/api/bookmarks?capture=none", object{"url": "https://www.example.com/video/1", "tags": []string{"mine"}}).
		AssertJSON(object{"tags": []string{"mine", "news", "video"}})
	api.GetJSON("/api/bookmarks?q=%23video").AssertJSON(object{"count": 1})

	// Only when it is added: tags removed later stay removed.
	api.PostJSON("/api/bookmarks?capture=none", object{"url": "https://www.example.com/video/1", "tags": []string{"mine"}}).
		AssertJSON(object{"tags": []string{"mine"}}).
		AssertJSONCount("tags", 1)
}

func TestTheCheckSaysWhichTagsWouldBeAdded(t *testing.T) {
	client, api := newAPI(t)
	httpclienttest.New(client).Respond("example.com/*", httpclienttest.Text("<title>Page</title>"))
	api.PatchJSON("/api/settings", object{"auto_tag_rules": "example.com news reading"})

	api.GetJSON("/api/bookmarks/check?url=https://example.com/a").
		AssertOK().
		AssertJSON(object{"auto_tags": []string{"news", "reading"}, "metadata": object{"title": "Page"}})
}

func TestANewBookmarkIsSentToTheWaybackMachineWhenTheSettingIsOn(t *testing.T) {
	client, api := newAPI(t)
	queued := queuetest.New(client)

	api.PostJSON("/api/bookmarks?capture=none", object{"url": "https://example.com/a"})
	queued.AssertNotPushed[jobs.SaveToWayback]()

	api.PatchJSON("/api/settings", object{"wayback_enabled": true})
	id := apiID(apiSave(api, object{"url": "https://example.com/b"}))
	queued.AssertPushed(bookmarkJob(id, func(job jobs.SaveToWayback) int64 { return job.Bookmark.ID }))

	api.PostJSON("/api/bookmarks?capture=none", object{"url": "https://example.com/b", "title": "Again"})
	queued.AssertPushedTimes[jobs.SaveToWayback](1)
}
