package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

type FFmpeg struct {
	Runner              Runner
	Binary, ProbeBinary string
}

func (p *FFmpeg) GIF(ctx context.Context, source, output string, request Request, progress func(int) error) error {
	duration := float64(request.EndMS-request.StartMS) / 1000
	updates := newProgressWriter(func(line string) error {
		if !strings.HasPrefix(line, "out_time_us=") {
			return nil
		}
		value, err := strconv.ParseFloat(strings.TrimPrefix(line, "out_time_us="), 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return nil
		}
		return progress(min(99, max(0, int(value/(duration*1000000)*100))))
	})
	filter := "fps=12,scale=480:720:force_original_aspect_ratio=decrease:flags=lanczos,split[a][b];[a]palettegen=max_colors=128[p];[b][p]paletteuse=dither=bayer:bayer_scale=3"
	err := p.Runner.Run(ctx, updates, p.Binary, "-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-threads", "2", "-protocol_whitelist", "file,pipe", "-ss", fmt.Sprintf("%.3f", float64(request.StartMS)/1000), "-i", source, "-t", fmt.Sprintf("%.3f", duration), "-an", "-filter_complex_threads", "1", "-filter_complex", filter, "-threads", "2", "-loop", "0", "-fs", strconv.FormatInt(MaxGIFBytes, 10), "-progress", "pipe:1", "-nostats", output)
	if err != nil {
		return &Failure{"GIF conversion failed. Try a shorter clip.", err}
	}
	return nil
}

type Info struct {
	DurationMS  int64
	Container   string
	Brand       string
	VideoCodec  string
	AudioCodecs []string
}

func (i Info) MP4Container() bool {
	return slices.Contains(strings.Split(i.Container, ","), "mp4") && strings.TrimSpace(i.Brand) != "qt"
}

func (i Info) MP4Codecs() bool {
	if i.VideoCodec != "h264" {
		return false
	}
	for _, codec := range i.AudioCodecs {
		if codec != "aac" && codec != "mp3" {
			return false
		}
	}
	return true
}

func (p *FFmpeg) MP4(ctx context.Context, source, output string) error {
	return p.Runner.Run(ctx, io.Discard, p.Binary, "-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-protocol_whitelist", "file,pipe", "-i", source, "-map", "0:v:0", "-map", "0:a?", "-c", "copy", "-movflags", "+faststart", "-fs", strconv.FormatInt(MaxInputBytes, 10), output)
}

func (p *FFmpeg) Probe(ctx context.Context, path string) (Info, error) {
	output := &limitedBuffer{limit: 8192}
	if err := p.Runner.Run(ctx, output, p.ProbeBinary, "-v", "error", "-protocol_whitelist", "file,pipe", "-show_entries", "format=duration,format_name:format_tags=major_brand:stream=width,height,codec_name,codec_type", "-of", "json", path); err != nil {
		return Info{}, err
	}
	var info struct {
		Format struct {
			Duration string `json:"duration"`
			Name     string `json:"format_name"`
			Tags     struct {
				Brand string `json:"major_brand"`
			} `json:"tags"`
		} `json:"format"`
		Streams []struct {
			Codec  string `json:"codec_name"`
			Type   string `json:"codec_type"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(output.Bytes(), &info); err != nil {
		return Info{}, err
	}
	result := Info{Container: info.Format.Name, Brand: info.Format.Tags.Brand}
	videos := 0
	for _, stream := range info.Streams {
		if stream.Type == "audio" {
			result.AudioCodecs = append(result.AudioCodecs, stream.Codec)
		}
		if stream.Type != "video" {
			continue
		}
		videos++
		if stream.Width <= 0 || stream.Height <= 0 || stream.Width > 1920 || stream.Height > 1080 {
			return Info{}, errors.New("unsupported video dimensions")
		}
		result.VideoCodec = stream.Codec
	}
	if videos != 1 || result.VideoCodec == "" {
		return Info{}, errors.New("unsupported video streams")
	}
	seconds, err := strconv.ParseFloat(info.Format.Duration, 64)
	if err != nil || seconds <= 0 || seconds > 86400 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return Info{}, errors.New("invalid duration")
	}
	result.DurationMS = int64(math.Round(seconds * 1000))
	return result, nil
}
