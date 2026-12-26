package factories

import (
	"github.com/google/uuid"
	"go.laravel.com/factory"

	"app/models"
)

func MediaItemFor(download models.Download) *factory.Factory[models.MediaItem] {
	return factory.New(func(fake *factory.Faker) models.MediaItem {
		return models.MediaItem{ID: uuid.NewString(), RunID: uuid.NewString(), DownloadID: download.ID, SourceID: "1001", Position: 1, Title: "Test video", Kind: "video", DurationMS: 60000, Selected: true, Format: "mp4", Status: models.Queued}
	})
}

var MisuseReport = factory.New(func(fake *factory.Faker) models.MisuseReport {
	return models.MisuseReport{URL: "https://x.com/i/status/123", Email: fake.Email(), Reason: "An example report explaining an alleged misuse."}
})
