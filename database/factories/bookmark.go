package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var Bookmark = factory.New(func(fake *factory.Faker) models.Bookmark {
	url := "https://example.com/" + fake.Unique().Slug()

	return models.Bookmark{
		URL:           url,
		URLNormalized: url,
		Title:         fake.Sentence(),
	}
})

func Unread(_ *factory.Faker, bookmark *models.Bookmark) {
	bookmark.Unread = true
}
