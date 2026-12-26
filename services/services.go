package services

import (
	"context"
	"os/exec"
	"sort"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/adapters/processes"
	"app/artifacts"
	"app/downloads"
	"app/media"
)

type Services struct {
	Media                  media.Pipeline
	Files                  artifacts.Store
	Downloads              *downloads.Service
	Archives               *downloads.Archiver
	ToolPaths              map[string]string
	PublicDownloadsEnabled bool
}

func New(env *config.Env, app *laravel.App, dispatcher downloads.Dispatcher) Services {
	binaries := map[string]string{"yt-dlp": env.String("YTDLP_BINARY", "yt-dlp"), "FFmpeg": env.String("FFMPEG_BINARY", "ffmpeg"), "FFprobe": env.String("FFPROBE_BINARY", "ffprobe")}
	runner := processes.LaravelRunner{}
	files := &artifacts.Local{Root: app.Config().App.StoragePath("app", "downloads")}
	return Services{
		Media:                  &media.Processor{Extractor: &media.YTDLP{Runner: runner, Binary: binaries["yt-dlp"]}, Converter: &media.FFmpeg{Runner: runner, Binary: binaries["FFmpeg"], ProbeBinary: binaries["FFprobe"]}},
		Files:                  files,
		Downloads:              &downloads.Service{Queue: dispatcher},
		Archives:               &downloads.Archiver{Files: files},
		ToolPaths:              binaries,
		PublicDownloadsEnabled: env.Bool("PUBLIC_DOWNLOADS_ENABLED", false),
	}
}
func From(ctx context.Context) *Services { return laravel.ServicesOf[*Services](ctx) }
func DownloadsAllowed(ctx context.Context) bool {
	return config.From(ctx).App.Env != config.Production || From(ctx).PublicDownloadsEnabled
}
func (s *Services) MissingTools() []string {
	missing := []string{}
	for name, binary := range s.ToolPaths {
		if _, err := exec.LookPath(binary); err != nil {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	return missing
}
