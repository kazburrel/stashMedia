package factories

import (
	"time"

	"github.com/google/uuid"
	"go.laravel.com/factory"

	"app/models"
)

var Download = factory.New(func(fake *factory.Faker) models.Download {
	return models.Download{ID: uuid.NewString(), Owner: "test-owner", Authorized: true, URL: "https://x.com/i/status/123", Status: models.Queued, ExpiresAt: fake.Now().Add(24 * time.Hour)}
})
