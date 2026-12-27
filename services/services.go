package services

import (
	"context"
	"net/http"
	"net/url"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"

	"app/adapters/conversions"
	"app/adapters/processes"
	"app/artifacts"
	"app/downloads"
	"app/media"
	"app/recaptcha"
)

type Services struct {
	MediaSlots             int
	Recaptcha              *recaptcha.Verifier
	PublicURL              string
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
	local := &artifacts.Local{Root: app.Config().App.StoragePath("app", "downloads")}
	var files artifacts.Store = local
	if disk := strings.TrimSpace(env.String("MEDIA_DISK")); disk != "" {
		files = &artifacts.Persistent{Scratch: local, Disk: disk}
	}
	publicURL := strings.TrimRight(app.Config().App.URL, "/")
	parsedURL, _ := url.Parse(publicURL)
	hostname := ""
	if parsedURL != nil {
		hostname = parsedURL.Hostname()
	}
	hostnames := []string{}
	hosts := strings.TrimSpace(env.String("RECAPTCHA_HOSTNAMES"))
	if hosts == "" {
		hosts = hostname
	}
	for _, host := range strings.Split(hosts, ",") {
		if host = strings.ToLower(strings.TrimSpace(host)); host != "" {
			hostnames = append(hostnames, host)
		}
	}
	score, scoreErr := strconv.ParseFloat(env.String("RECAPTCHA_MIN_SCORE", "0.5"), 64)
	if scoreErr != nil {
		score = -1
	}
	return Services{
		MediaSlots: min(2, max(1, env.Int("MEDIA_PROCESSING_SLOTS", 2))),
		PublicURL:  publicURL,
		Recaptcha: &recaptcha.Verifier{Enabled: env.Bool("RECAPTCHA_ENABLED", false), SiteKey: env.String("RECAPTCHA_SITE_KEY"), Secret: env.String("RECAPTCHA_SECRET_KEY"), Hostnames: hostnames, MinScore: score, Client: &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, Claim: func(ctx context.Context, digest string, ttl time.Duration) (bool, error) {
			return cache.Add(ctx, "recaptcha:used:"+digest, true, ttl)
		}},
		Media:                  &media.Processor{Extractor: &media.YTDLP{Runner: runner, Binary: binaries["yt-dlp"], FFmpegBinary: binaries["FFmpeg"]}, Converter: &conversions.Limited{Converter: &media.FFmpeg{Runner: runner, Binary: binaries["FFmpeg"], ProbeBinary: binaries["FFprobe"]}}},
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
