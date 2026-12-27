package media

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type Entry struct {
	Metadata   string
	SourceID   string
	Position   int
	Title      string
	Thumbnail  string
	Kind       string
	Qualities  []QualityOption
	DurationMS int64
}

type metadata struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Duration   float64 `json:"duration"`
	Thumbnail  string  `json:"thumbnail"`
	Thumbnails []struct {
		URL string `json:"url"`
	} `json:"thumbnails"`
	Formats []sourceFormat `json:"formats"`
	Entries []metadata     `json:"entries"`
}

var sourceIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

const sourceFormatSelector = "bv*[ext=mp4][height<=?720]/bv*[ext=mp4][height<=1080]"

type YTDLP struct {
	Runner       Runner
	Binary       string
	FFmpegBinary string
}

func (p *YTDLP) Inspect(ctx context.Context, postURL string) ([]Entry, error) {
	canonical, err := PostURL(postURL)
	if err != nil {
		return nil, err
	}
	output := &limitedBuffer{limit: 2 << 20}
	args := append(extractorArgs(), "--dump-single-json", "--skip-download", "--", canonical)
	if err := p.Runner.Run(ctx, output, p.Binary, args...); err != nil {
		return nil, &Failure{"This post could not be accessed anonymously. Use a public post containing videos or GIFs; login-only posts are not supported.", err}
	}
	entries, err := parseEntries(output.Bytes())
	if err != nil {
		return nil, &Failure{"No supported video or GIF could be identified in this post. Try another public post.", err}
	}
	return entries, nil
}

func (p *YTDLP) Download(ctx context.Context, url string, request Request, destination string, progress func(int) error) error {
	if !sourceIDPattern.MatchString(request.SourceID) || request.Position < 1 || request.Position > MaxItems {
		return &Failure{Message: "Invalid media identifier."}
	}
	if _, err := PostURL(url); err != nil {
		return err
	}
	if request.Metadata == "" {
		return &Failure{Message: "Inspect this post again before downloading."}
	}
	err := p.downloadMetadata(ctx, request, destination, progress)
	if err == nil || ctx.Err() != nil || !expiredMediaURL(err) {
		return err
	}
	entries, err := p.Inspect(ctx, url)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.SourceID == request.SourceID {
			if err := request.Validate(entry.DurationMS); err != nil {
				return &Failure{Message: err.Error()}
			}
			request.Metadata = entry.Metadata
			if err := os.Remove(destination); err != nil && !os.IsNotExist(err) {
				return err
			}
			return p.downloadMetadata(ctx, request, destination, progress)
		}
	}
	return &Failure{Message: "The post's media changed. Inspect the post again before downloading."}
}

func (p *YTDLP) downloadMetadata(ctx context.Context, request Request, destination string, progress func(int) error) error {
	var info metadata
	if len(request.Metadata) > 2<<20 || json.Unmarshal([]byte(request.Metadata), &info) != nil || info.ID != request.SourceID || len(info.Formats) == 0 {
		return &Failure{Message: "The saved media metadata is invalid. Inspect this post again."}
	}
	var snapshot map[string]json.RawMessage
	if err := json.Unmarshal([]byte(request.Metadata), &snapshot); err != nil {
		return err
	}
	if raw, ok := snapshot["_type"]; ok {
		var kind string
		if json.Unmarshal(raw, &kind) != nil || kind != "video" {
			return &Failure{Message: "The saved metadata does not contain a resolved media item."}
		}
	}
	// yt-dlp otherwise retries arbitrary download errors by extracting webpage_url...
	delete(snapshot, "webpage_url")
	data, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(destination), "metadata-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	updates := newProgressWriter(func(line string) error {
		if !strings.HasPrefix(line, "download:") {
			return nil
		}
		value, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "download:"), "%")), 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return nil
		}
		return progress(min(100, max(0, int(value))))
	})
	selector := sourceFormatSelector
	if request.Quality != "" {
		quality := request.Quality
		if request.Format == "gif" {
			quality = map[string]string{"small": "360", "balanced": "480", "high": "720", "": "480"}[request.GIFPreset]
			if _, err := PlanQuality(request.Metadata, quality); err != nil {
				quality = "original"
			}
		}
		plan, err := PlanQuality(request.Metadata, quality)
		if err != nil {
			return &Failure{Message: err.Error()}
		}
		selector = plan.Selector
	}
	args := append(extractorArgs(), "--load-info-json", file.Name(), "--match-filters", "id = '"+request.SourceID+"'", "--newline", "--progress", "--progress-delta", "1", "--progress-template", "download:download:%(progress._percent_str)s", "--max-filesize", strconv.FormatInt(MaxInputBytes, 10), "--concurrent-fragments", "1", "--no-part", "--fixup", "never", "-f", selector, "-S", "proto", "-o", destination)
	args = append(args, "--merge-output-format", "mp4")
	if p.FFmpegBinary != "" {
		args = append(args, "--ffmpeg-location", p.FFmpegBinary)
	}
	if err := p.Runner.Run(ctx, updates, p.Binary, args...); err != nil {
		if strings.Contains(err.Error(), "Requested format is not available") {
			return &Failure{"No supported MP4 video stream is available at 1080p or below for this item.", err}
		}
		return &Failure{"The download failed. The post may be unavailable, too large, or temporarily rate limited.", err}
	}
	return nil
}

func expiredMediaURL(err error) bool {
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "http error 403") || strings.Contains(message, "http error 410") || strings.Contains(message, "url has expired") || strings.Contains(message, "url expired")
}

func extractorArgs() []string {
	return []string{"--ignore-config", "--no-warnings", "--yes-playlist", "--use-extractors", "Twitter", "--socket-timeout", "15", "--retries", "1", "--extractor-retries", "1"}
}

func parseEntries(data []byte) ([]Entry, error) {
	var root metadata
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	entries := root.Entries
	var raw struct {
		Entries []json.RawMessage `json:"entries"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	snapshots := raw.Entries
	if entries == nil {
		entries = []metadata{root}
		snapshots = []json.RawMessage{data}
	}
	if len(entries) == 0 || len(entries) > MaxItems {
		return nil, errors.New("unsupported number of attachments")
	}
	result := make([]Entry, 0, len(entries))
	seen := map[string]bool{}
	for index, info := range entries {
		if !sourceIDPattern.MatchString(info.ID) || seen[info.ID] || len(info.Formats) == 0 || math.IsNaN(info.Duration) || math.IsInf(info.Duration, 0) || info.Duration < 0 || info.Duration > 86400 {
			return nil, errors.New("invalid media metadata")
		}
		seen[info.ID] = true
		kind, hasVideo := "video", false
		for _, format := range info.Formats {
			if format.Vcodec != "none" {
				hasVideo = true
			}
			parsed, err := url.Parse(format.URL)
			if err == nil && parsed.Hostname() == "video.twimg.com" && strings.HasPrefix(parsed.Path, "/tweet_video/") {
				kind = "gif"
			}
		}
		if !hasVideo {
			return nil, errors.New("audio-only media is not supported")
		}
		thumb := publicThumbnail(info.Thumbnail)
		for _, image := range info.Thumbnails {
			if candidate := publicThumbnail(image.URL); candidate != "" {
				thumb = candidate
				break
			}
		}
		title := []rune(strings.TrimSpace(info.Title))
		if len(title) > 160 {
			title = title[:160]
		}
		result = append(result, Entry{Qualities: QualityOptions(string(snapshots[index])), Metadata: string(snapshots[index]), SourceID: info.ID, Position: index + 1, Title: string(title), Thumbnail: thumb, Kind: kind, DurationMS: int64(math.Round(info.Duration * 1000))})
	}
	return result, nil
}

func publicThumbnail(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return ""
	}
	if u.Host != "pbs.twimg.com" && u.Host != "video.twimg.com" {
		return ""
	}
	u.Fragment = ""
	return u.String()
}
