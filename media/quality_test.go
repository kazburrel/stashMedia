package media

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
)

func snapshot(formats ...sourceFormat) string {
	data, _ := json.Marshal(struct {
		ID       string         `json:"id"`
		Duration float64        `json:"duration"`
		Formats  []sourceFormat `json:"formats"`
	}{"fixture", 8, formats})
	return string(data)
}
func rendition(id string, w, h int, bytes int64) sourceFormat {
	return sourceFormat{ID: id, Ext: "mp4", Vcodec: "avc1", Acodec: "none", Width: w, Height: h, Bytes: bytes}
}

func TestQualityPrefersNativeRenditionsAndPreservesOriginal(t *testing.T) {
	data := snapshot(rendition("hd", 1920, 1080, 9000), rendition("medium", 1280, 720, 5000), rendition("small", 640, 360, 2000))
	for _, test := range []struct {
		quality, selector string
		transcode         bool
		bytes             int64
	}{{"original", "hd", false, 9000}, {"1080", "hd", false, 9000}, {"720", "medium", false, 5000}, {"480", "medium", true, 5000}, {"360", "small", false, 2000}} {
		plan, err := PlanQuality(data, test.quality)
		if err != nil || plan.Selector != test.selector || plan.Transcode != test.transcode || plan.EstimatedBytes != test.bytes {
			t.Fatalf("%s: %+v, %v", test.quality, plan, err)
		}
	}
	options := QualityOptions(data)
	if len(options) != 5 {
		t.Fatal("missing quality options")
	}
	for _, option := range options {
		if option.Value == "480" && (option.EstimatedBytes != 0 || option.Width != 852 || option.Height != 480) {
			t.Fatalf("invented compressed size or wrong aspect ratio: %+v", option)
		}
	}
}

func TestQualityRejectsUpscalingInvalidValuesAndResourceExcess(t *testing.T) {
	data := snapshot(rendition("small", 640, 360, 2000))
	for _, quality := range []string{"1080", "720", "480", "4k", "-1", "720;rm", "640x360"} {
		if _, err := PlanQuality(data, quality); err == nil {
			t.Fatalf("accepted unsupported %s", quality)
		}
	}
	if options := QualityOptions(data); len(options) != 2 || options[1].Value != "360" {
		t.Fatalf("offered upscaling: %+v", options)
	}
	oversized := snapshot(rendition("4k", 3840, 2160, 100), rendition("hd", 1920, 1080, 100))
	if _, err := PlanQuality(oversized, "original"); err == nil {
		t.Fatal("unbounded original quality")
	}
	if plan, err := PlanQuality(oversized, "1080"); err != nil || plan.Selector != "hd" {
		t.Fatal("safe lower source unavailable", err)
	}
	if _, err := PlanQuality(snapshot(rendition("huge", 1280, 720, MaxInputBytes+1)), "original"); err == nil {
		t.Fatal("oversized source accepted")
	}
}

func TestPortraitQualitiesAndUnknownDimensions(t *testing.T) {
	data := snapshot(rendition("portrait", 1080, 1920, 0))
	plan, err := PlanQuality(data, "720")
	if err != nil || !plan.Transcode {
		t.Fatal("portrait resolution failed", err)
	}
	options := QualityOptions(data)
	for _, option := range options {
		if option.Value == "720" && (option.Width != 720 || option.Height != 1280) {
			t.Fatal("portrait ratio not preserved")
		}
	}
	options = QualityOptions(snapshot(rendition("unknown", 0, 0, 0)))
	if len(options) != 1 || !options[0].Supported {
		t.Fatal("invented source dimensions")
	}
}

func TestQualityRetainsAvailableAudio(t *testing.T) {
	video := rendition("video", 1280, 720, 1000)
	audio := sourceFormat{ID: "audio", Ext: "m4a", Vcodec: "none", Acodec: "mp4a", Bytes: 200, Bitrate: 96}
	plan, err := PlanQuality(snapshot(video, audio), "original")
	if err != nil || plan.Selector != "video+audio" || plan.EstimatedBytes != 1200 {
		t.Fatalf("audio lost: %+v, %v", plan, err)
	}
	combined := rendition("combined", 1280, 720, 1400)
	combined.Acodec = "mp4a"
	plan, err = PlanQuality(snapshot(video, audio, combined), "720")
	if err != nil || plan.Selector != "combined" {
		t.Fatal("combined source should avoid merging")
	}
}

func TestGIFPresetsAreBoundedAndConversionUsesTwoPasses(t *testing.T) {
	for _, name := range []string{"small", "balanced", "high"} {
		settings, err := GIFPreset(name)
		if err != nil || settings.Width > 640 || settings.Height > 960 || settings.FPS > 15 || settings.Colors > 192 {
			t.Fatal("unbounded preset")
		}
	}
	if _, err := GIFPreset("unlimited"); err == nil {
		t.Fatal("accepted untrusted preset")
	}
	runner := &fakeRunner{}
	request := Request{Format: "gif", GIFPreset: "small", StartMS: 2000, EndMS: 6000}
	if err := (&FFmpeg{Runner: runner, Binary: "ffmpeg"}).GIF(t.Context(), "source.mp4", filepath.Join(t.TempDir(), "result.gif"), request, func(int) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if len(runner.commands) != 2 {
		t.Fatal("GIF is not rendered in bounded passes")
	}
	first, second := runner.commands[0].args, runner.commands[1].args
	if !slices.Contains(first, "-frames:v") || !slices.Contains(second, "-filter_complex") {
		t.Fatal("palette pass missing")
	}
	if !slices.Contains(second, "1") || !slices.Contains(second, "-threads") {
		t.Fatal("thread limit missing")
	}
}

func TestCompressionCommandUsesBoundedStreamingAndAudio(t *testing.T) {
	runner := &fakeRunner{}
	err := (&FFmpeg{Runner: runner, Binary: "ffmpeg"}).Compress(t.Context(), "source.mp4", "result.mp4", Request{Quality: "360"}, Info{Width: 1280, Height: 720, DurationMS: 8000}, func(int) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	args := runner.commands[0].args
	for _, flag := range []string{"libx264", "aac", "96k", "veryfast", "25", "scale=640:360:flags=bicubic", "0:a:0?", "-fs"} {
		if !slices.Contains(args, flag) {
			t.Fatalf("missing bounded compression option %s", flag)
		}
	}
}
