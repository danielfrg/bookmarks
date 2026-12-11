package actions

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// UpdateSettings writes values, columns of the settings as model.Update takes them: the settings
// a request left out stay as they are.
func UpdateSettings(ctx context.Context, values db.Values) (models.Settings, error) {
	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		return models.Settings{}, err
	}

	if err := model.Update(ctx, &settings, values); err != nil {
		return models.Settings{}, err
	}

	return settings, nil
}
