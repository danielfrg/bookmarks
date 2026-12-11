package jobs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/queue"

	"app/models"
	"app/services"
	"app/services/fetch"
)

const wayback = "https://web.archive.org"

// SaveToWayback asks the Wayback Machine to save the bookmark's page, and remembers the snapshot's address.
type SaveToWayback struct {
	Bookmark models.Bookmark `json:"bookmark" queue:"model"`
}

func (SaveToWayback) JobOptions() queue.Options {
	return queue.Options{
		Tries:   3,
		Backoff: []time.Duration{time.Minute, 5 * time.Minute},
		Timeout: 2 * time.Minute,
	}
}

func (j SaveToWayback) Handle(ctx context.Context) error {
	bookmark := j.Bookmark

	saved, err := services.From(ctx).Fetcher.Get(ctx, wayback+"/save/"+bookmark.URL, 1<<20)
	if errors.Is(err, fetch.ErrBlockedAddress) {
		return queue.Fail(err)
	}
	if err != nil {
		return err
	}
	if !saved.IsSuccess() {
		return fmt.Errorf("the Wayback Machine answered %d", saved.Status)
	}

	// A save normally ends on the snapshot; when it does not, the snapshot nearest to when
	// the bookmark was added is the one...
	snapshot := saved.FinalURL
	if !strings.Contains(snapshot, "/web/") {
		snapshot = fmt.Sprintf("%s/web/%s/%s", wayback, bookmark.CreatedAt.UTC().Format("20060102150405"), bookmark.URL)
	}

	_, err = db.Table("bookmarks").WhereEq("id", bookmark.ID).Update(ctx, db.Values{"web_archive_url": snapshot})

	return err
}
