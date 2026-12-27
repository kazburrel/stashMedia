package media

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

type QualityOption struct {
	Value          string `json:"value"`
	Label          string `json:"label"`
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	EstimatedBytes int64  `json:"estimated_bytes"`
	Transcode      bool   `json:"transcode"`
	Supported      bool   `json:"supported"`
}

type sourceFormat struct {
	AudioID     string  `json:"-"`
	ID          string  `json:"format_id"`
	URL         string  `json:"url"`
	Ext         string  `json:"ext"`
	Vcodec      string  `json:"vcodec"`
	Acodec      string  `json:"acodec"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	Bytes       int64   `json:"filesize"`
	ApproxBytes int64   `json:"filesize_approx"`
	Bitrate     float64 `json:"tbr"`
}

type QualityPlan struct {
	Selector       string
	Width, Height  int
	EstimatedBytes int64
	Transcode      bool
}

func boundedDimensions(width, height int) bool {
	return width > 0 && height > 0 && width <= 1920 && height <= 1920 && int64(width)*int64(height) <= 1920*1080
}
func shortEdge(width, height int) int {
	if width <= 0 || height <= 0 {
		return 0
	}
	return min(width, height)
}
func qualityHeight(quality string) (int, error) {
	switch quality {
	case "", "original":
		return 0, nil
	case "1080", "720", "480", "360":
		value, _ := strconv.Atoi(quality)
		return value, nil
	}
	return 0, errors.New("Choose Original, 1080p, 720p, 480p or 360p.")
}

func sourceFormats(snapshot string) ([]sourceFormat, float64, error) {
	var info struct {
		Formats  []sourceFormat `json:"formats"`
		Duration float64        `json:"duration"`
	}
	if json.Unmarshal([]byte(snapshot), &info) != nil || len(info.Formats) == 0 {
		return nil, 0, errors.New("Inspect this post again before choosing quality.")
	}
	formats := make([]sourceFormat, 0, len(info.Formats))
	hasCombined := false
	var audio sourceFormat
	for _, f := range info.Formats {
		if f.Vcodec == "none" && f.Acodec != "" && f.Acodec != "none" && (f.Ext == "m4a" || f.Ext == "mp4") && sourceIDPattern.MatchString(f.ID) && f.Bitrate >= audio.Bitrate {
			audio = f
		}
		if f.Vcodec != "none" && (f.Ext == "mp4" || f.Ext == "") && f.Acodec != "" && f.Acodec != "none" {
			hasCombined = true
		}
	}
	for _, f := range info.Formats {
		if f.Vcodec == "none" || (f.Ext != "mp4" && f.Ext != "") {
			continue
		}
		if hasCombined && (f.Acodec == "none" || f.Acodec == "") {
			continue
		}
		if f.ID != "" && !sourceIDPattern.MatchString(f.ID) {
			continue
		}
		if !hasCombined && audio.ID != "" {
			f.AudioID = audio.ID
			f.Acodec = audio.Acodec
			if f.Bytes > 0 && audio.Bytes > 0 {
				f.Bytes += audio.Bytes
			} else {
				f.Bytes = 0
			}
			if f.ApproxBytes > 0 && audio.ApproxBytes > 0 {
				f.ApproxBytes += audio.ApproxBytes
			} else {
				f.ApproxBytes = 0
			}
			if f.Bitrate > 0 && audio.Bitrate > 0 {
				f.Bitrate += audio.Bitrate
			} else {
				f.Bitrate = 0
			}
		}
		formats = append(formats, f)
	}
	if len(formats) == 0 {
		return nil, 0, errors.New("No supported MP4 source is available.")
	}
	sort.SliceStable(formats, func(i, j int) bool {
		a, b := shortEdge(formats[i].Width, formats[i].Height), shortEdge(formats[j].Width, formats[j].Height)
		if a != b {
			return a > b
		}
		if formats[i].Bitrate != formats[j].Bitrate {
			return formats[i].Bitrate > formats[j].Bitrate
		}
		return formats[i].ID < formats[j].ID
	})
	return formats, info.Duration, nil
}

func compatibleCodecs(f sourceFormat) bool {
	video := f.Vcodec == "" || f.Vcodec == "h264" || strings.HasPrefix(f.Vcodec, "avc1")
	audio := f.Acodec == "" || f.Acodec == "none" || f.Acodec == "aac" || f.Acodec == "mp3" || strings.HasPrefix(f.Acodec, "mp4a")
	return video && audio
}

func estimatedBytes(f sourceFormat, duration float64) int64 {
	if f.Bytes > 0 {
		return f.Bytes
	}
	if f.ApproxBytes > 0 {
		return f.ApproxBytes
	}
	estimate := f.Bitrate * 1000 / 8 * duration
	if f.Bitrate > 0 && duration > 0 && !math.IsInf(estimate, 0) && estimate < 1<<40 {
		return int64(estimate)
	}
	return 0
}

func PlanQuality(snapshot, quality string) (QualityPlan, error) {
	target, err := qualityHeight(quality)
	if err != nil {
		return QualityPlan{}, err
	}
	formats, duration, err := sourceFormats(snapshot)
	if err != nil {
		return QualityPlan{}, err
	}
	chosen := formats[0]
	if target > 0 {
		found := false
		for _, f := range formats {
			edge := shortEdge(f.Width, f.Height)
			if edge < target || !boundedDimensions(f.Width, f.Height) || f.Bytes > MaxInputBytes {
				continue
			}
			chosen = f
			found = true
		}
		if !found {
			return QualityPlan{}, errors.New("That resolution is not supported by this source within the processing limits.")
		}
	} else if !compatibleCodecs(chosen) {
		return QualityPlan{}, errors.New("Original codecs are not supported for MP4. Choose a compressed resolution or GIF.")
	} else if shortEdge(chosen.Width, chosen.Height) > 0 && !boundedDimensions(chosen.Width, chosen.Height) {
		return QualityPlan{}, errors.New("Original quality exceeds the processing resolution limit. Choose a smaller source rendition.")
	}
	if chosen.Bytes > MaxInputBytes {
		return QualityPlan{}, errors.New("This source exceeds the 100 MiB download limit.")
	}
	selector := chosen.ID
	if selector == "" {
		selector = "bv*[ext=mp4]"
	}
	if chosen.AudioID != "" {
		selector += "+" + chosen.AudioID
	}
	return QualityPlan{Selector: selector, Width: chosen.Width, Height: chosen.Height, EstimatedBytes: estimatedBytes(chosen, duration), Transcode: target > 0 && (shortEdge(chosen.Width, chosen.Height) > target || !compatibleCodecs(chosen))}, nil
}

func QualityOptions(snapshot string) []QualityOption {
	options := make([]QualityOption, 0, 5)
	for _, value := range []string{"original", "1080", "720", "480", "360"} {
		plan, err := PlanQuality(snapshot, value)
		if value != "original" && err != nil {
			continue
		}
		label := "Original quality"
		if value != "original" {
			label = value + "p"
		}
		option := QualityOption{Value: value, Label: label, Supported: err == nil, Width: plan.Width, Height: plan.Height, EstimatedBytes: plan.EstimatedBytes, Transcode: plan.Transcode}
		if err != nil {
			option.Label = "Original quality unavailable within processing limits"
		}
		if plan.Transcode {
			height, _ := qualityHeight(value)
			option.Width, option.Height = fitDimensions(plan.Width, plan.Height, height)
			option.EstimatedBytes = 0
		}
		options = append(options, option)
	}
	return options
}

func fitDimensions(width, height, edge int) (int, int) {
	if edge <= 0 || shortEdge(width, height) <= edge {
		return width, height
	}
	ratio := float64(edge) / float64(shortEdge(width, height))
	return max(2, int(float64(width)*ratio)/2*2), max(2, int(float64(height)*ratio)/2*2)
}

type GIFSettings struct{ Width, Height, FPS, Colors int }

func GIFPreset(name string) (GIFSettings, error) {
	switch name {
	case "small":
		return GIFSettings{320, 480, 8, 64}, nil
	case "", "balanced":
		return GIFSettings{480, 720, 12, 128}, nil
	case "high":
		return GIFSettings{640, 960, 15, 192}, nil
	}
	return GIFSettings{}, fmt.Errorf("Choose a Small, Balanced or High GIF preset.")
}
