package media_test

import (
	"app/artifacts"
	"app/media"
	"context"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type localToolRunner struct {
	fixtureURL                          string
	inspections, downloads, conversions int
	ytdlp, ffmpeg, ffprobe              string
}

func (r *localToolRunner) Run(ctx context.Context, out io.Writer, binary string, args ...string) error {
	args = slices.Clone(args)
	if binary == r.ytdlp {
		args = append([]string{"--enable-file-urls", "--no-cache-dir"}, args...)
		for i, arg := range args {
			if arg == "Twitter" {
				args[i] = "Generic"
			}
			if strings.HasPrefix(arg, "https://x.com/") {
				args[i] = r.fixtureURL
			}
		}
		if slices.Contains(args, "--dump-single-json") {
			r.inspections++
		} else {
			r.downloads++
		}
	}
	if binary == r.ffmpeg {
		r.conversions++
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Stdout = out
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func TestPipelineWithAuthorisedSilentFixtureAndRealTools(t *testing.T) {
	if os.Getenv("STASHMEDIA_TOOL_TESTS") != "1" {
		t.Skip("set STASHMEDIA_TOOL_TESTS=1 to exercise installed yt-dlp, FFmpeg and FFprobe with generated silent media")
	}
	tools := []string{"yt-dlp", "ffmpeg", "ffprobe"}
	for i, tool := range tools {
		binary, err := exec.LookPath("/opt/homebrew/bin/" + tool)
		if err != nil {
			binary, err = exec.LookPath(tool)
		}
		if err != nil {
			t.Fatal(err)
		}
		tools[i] = binary
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "fixture.mp4")
	cmd := exec.CommandContext(t.Context(), tools[1], "-nostdin", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=24", "-t", "8", "-an", "-c:v", "libx264", "-preset", "fast", "-crf", "23", source)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate silent source: %v: %s", err, output)
	}
	runner := &localToolRunner{fixtureURL: (&url.URL{Scheme: "file", Path: source}).String(), ytdlp: tools[0], ffmpeg: tools[1], ffprobe: tools[2]}
	converter := &media.FFmpeg{Runner: runner, Binary: tools[1], ProbeBinary: tools[2]}
	pipeline := &media.Processor{Extractor: &media.YTDLP{Runner: runner, Binary: tools[0]}, Converter: converter}
	entries, err := pipeline.Inspect(t.Context(), "https://x.com/i/status/123")
	if err != nil {
		t.Fatal(err)
	}
	files := &artifacts.Local{Root: filepath.Join(dir, "outputs")}
	for _, format := range []string{"mp4", "gif"} {
		workspace, err := files.Prepare(t.Context(), artifacts.Key{DownloadID: "post", ItemID: format, RunID: "attempt"})
		if err != nil {
			t.Fatal(err)
		}
		req := media.Request{SourceID: entries[0].SourceID, Position: 1, Metadata: entries[0].Metadata, DurationMS: entries[0].DurationMS, Format: format}
		if format == "gif" {
			req.StartMS = 2000
			req.EndMS = 6000
		}
		start := time.Now()
		if _, err := pipeline.Process(t.Context(), "https://x.com/i/status/123", workspace, req, func(string, int) error { return nil }); err != nil {
			t.Fatal(err)
		}
		output, err := converter.Probe(t.Context(), workspace.Path("result."+format))
		if err != nil {
			t.Fatal(err)
		}
		if format == "mp4" && (!output.MP4Container() || !output.MP4Codecs() || runner.conversions != 0) {
			t.Fatal("MP4 fast path was lost")
		}
		if format == "gif" && (output.DurationMS != 4000 || output.VideoCodec != "gif") {
			t.Fatalf("invalid GIF: %+v", output)
		}
		snapshots, _ := filepath.Glob(filepath.Join(filepath.Dir(workspace.Path("source.mp4")), "metadata-*.json"))
		if len(snapshots) != 0 {
			t.Fatal("temporary extraction metadata remains")
		}
		t.Logf("%s local processing=%s", format, time.Since(start))
	}
	if runner.inspections != 1 || runner.downloads != 2 || runner.conversions != 1 {
		t.Fatalf("inspections=%d, downloads=%d, conversions=%d", runner.inspections, runner.downloads, runner.conversions)
	}
	t.Log("observed: 1 initial extraction, 2 metadata-based downloads, 1 GIF conversion; no X or queue requests")
	t.Run("remux transport stream without encoding", func(t *testing.T) {
		transport := filepath.Join(dir, "transport.ts")
		cmd := exec.CommandContext(t.Context(), tools[1], "-nostdin", "-hide_banner", "-loglevel", "error", "-i", source, "-c", "copy", "-f", "mpegts", transport)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("generate transport fixture: %v: %s", err, output)
		}
		if err := os.Rename(transport, source); err != nil {
			t.Fatal(err)
		}
		workspace, err := files.Prepare(t.Context(), artifacts.Key{DownloadID: "post", ItemID: "remux", RunID: "attempt"})
		if err != nil {
			t.Fatal(err)
		}
		request := media.Request{SourceID: entries[0].SourceID, Position: 1, Metadata: entries[0].Metadata, Format: "mp4"}
		if _, err := pipeline.Process(t.Context(), "https://x.com/i/status/123", workspace, request, func(string, int) error { return nil }); err != nil {
			t.Fatal(err)
		}
		output, err := converter.Probe(t.Context(), workspace.Path("result.mp4"))
		if err != nil || !output.MP4Container() || !output.MP4Codecs() || runner.conversions != 2 || runner.inspections != 1 {
			t.Fatalf("invalid remux: %+v, %v", output, err)
		}
	})
}
