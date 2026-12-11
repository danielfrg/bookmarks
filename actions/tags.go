package actions

import (
	"context"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services/search"
)

// RenameTag renames tag to name, a single normalized name. When a tag with that name exists, this
// tag's bookmarks move to it and this tag is deleted. Returns the tag that now carries the name.
func RenameTag(ctx context.Context, tag models.Tag, name string) (models.Tag, error) {
	if tag.Name == name {
		return tag, nil
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.Tag, error) {
		tagged, err := bookmarkIDs(ctx, tag)
		if err != nil {
			return models.Tag{}, err
		}

		existing, err := model.Query[models.Tag]().WhereEq("name", name).First(ctx)
		switch {
		case db.IsNotFound(err):
			err = model.Update(ctx, &tag, db.Values{"name": name})
		case err == nil:
			tag, err = mergeTag(ctx, tag, existing, tagged)
		}
		if err != nil {
			return models.Tag{}, err
		}

		return tag, reindex(ctx, tagged)
	})
}

// DeleteTag deletes tag and removes it from every bookmark.
func DeleteTag(ctx context.Context, tag models.Tag) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		tagged, err := bookmarkIDs(ctx, tag)
		if err != nil {
			return err
		}
		if err := model.Delete(ctx, &tag); err != nil {
			return err
		}

		return reindex(ctx, tagged)
	})
}

func mergeTag(ctx context.Context, from, into models.Tag, tagged []int64) (models.Tag, error) {
	alreadyLinked, err := bookmarkIDs(ctx, into)
	if err != nil {
		return models.Tag{}, err
	}
	toMove := slices.DeleteFunc(slices.Clone(tagged), func(id int64) bool {
		return slices.Contains(alreadyLinked, id)
	})

	if len(toMove) > 0 {
		if err := model.Attach(ctx, &into, "bookmarks", toMove...); err != nil {
			return models.Tag{}, err
		}
	}

	return into, model.Delete(ctx, &from)
}

func bookmarkIDs(ctx context.Context, tag models.Tag) ([]int64, error) {
	return db.Table("bookmark_tag").WhereEq("tag_id", tag.ID).Pluck[int64](ctx, "bookmark_id")
}

func reindex(ctx context.Context, bookmarkIDs []int64) error {
	for _, id := range bookmarkIDs {
		if err := search.Index(ctx, id); err != nil {
			return err
		}
	}

	return nil
}
