package downloads

import (
	"context"

	"app/actions"
	"app/media"
	"app/models"
)

type Dispatcher interface {
	Inspect(context.Context, string) error
	Process(context.Context, string, string) error
}

type Service struct{ Queue Dispatcher }

func (s *Service) Submit(ctx context.Context, owner, url string, authorized bool) (models.Download, error) {
	if !authorized {
		return models.Download{}, &actions.InputError{Message: "Confirm that you own this media or have permission to download it."}
	}
	canonical, err := media.PostURL(url)
	if err != nil {
		return models.Download{}, &actions.InputError{Message: err.Error()}
	}
	download, err := actions.CreateDownload(ctx, owner, canonical, authorized)
	if err != nil {
		return download, err
	}
	if err := s.Queue.Inspect(ctx, download.ID); err != nil {
		_ = actions.FailDownload(ctx, download.ID, err)
		return download, err
	}
	return download, nil
}

func (s *Service) Select(ctx context.Context, download models.Download, selection []actions.Selection) error {
	items, err := actions.SelectMedia(ctx, download, selection)
	if err != nil {
		return err
	}
	for _, item := range items {
		if err := s.Queue.Process(ctx, item.ID, item.RunID); err != nil {
			if updateErr := actions.FailMediaItem(ctx, item.ID, item.RunID, err); updateErr != nil {
				return updateErr
			}
		}
	}
	return nil
}
