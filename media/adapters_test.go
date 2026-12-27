package media

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type recordedCommand struct {
	program string
	args    []string
}
type fakeRunner struct {
	commands []recordedCommand
	output   string
	err      error
}

func (r *fakeRunner) Run(ctx context.Context, out io.Writer, program string, args ...string) error {
	r.commands = append(r.commands, recordedCommand{program: program, args: slices.Clone(args)})
	_, err := io.WriteString(out, r.output)
	if err != nil {
		return err
	}
	return r.err
}

func TestYTDLPAdapterDownloadsOnlyTheRequestedMedia(t *testing.T) {
	runner := &fakeRunner{output: "download: 20%\ndownload: 100%\n"}
	adapter := &YTDLP{Runner: runner, Binary: "replaceable-downloader"}
	var progress []int
	err := adapter.Download(t.Context(), "https://twitter.com/example/status/123?s=20", Request{SourceID: "1002", Position: 2, Metadata: `{"id":"1002","formats":[{"url":"https://video.twimg.com/a.mp4"}]}`}, filepath.Join(t.TempDir(), "source.mp4"), func(value int) error { progress = append(progress, value); return nil })
	if err != nil {
		t.Fatal(err)
	}
	command := runner.commands[0]
	for flag, want := range map[string]string{"--match-filters": "id = '1002'"} {
		index := slices.Index(command.args, flag)
		if index < 0 || index+1 >= len(command.args) || command.args[index+1] != want {
			t.Fatalf("missing selected-item restriction %s: %+v", flag, command)
		}
	}
	if command.program != "replaceable-downloader" || !slices.Contains(command.args, "--ignore-config") || !slices.Contains(command.args, "--load-info-json") || slices.Contains(command.args, "https://x.com/i/status/123") || !slices.Equal(progress, []int{20, 100}) {
		t.Fatalf("unexpected download invocation or progress: %+v, %v", command, progress)
	}
}

func TestFFmpegAdapterProbesWithoutDependingOnInstalledBinaries(t *testing.T) {
	runner := &fakeRunner{output: `{"format":{"duration":"1.75"},"streams":[{"codec_type":"video","codec_name":"h264","width":480,"height":270}]}`}
	adapter := &FFmpeg{Runner: runner, Binary: "convert-tool", ProbeBinary: "probe-tool"}
	duration, err := adapter.Probe(t.Context(), "/work/source.mp4")
	if err != nil || duration.DurationMS != 1750 || runner.commands[0].program != "probe-tool" {
		t.Fatalf("unexpected probe: %+v, %v", duration, err)
	}
	runner.output = `{"format":{"duration":"1"},"streams":[{"width":100000,"height":270}]}`
	if _, err := adapter.Probe(t.Context(), "/work/source.mp4"); err == nil {
		t.Fatal("accepted excessive video dimensions")
	}
}

func TestMissingSourceFormatsHaveAnActionableFailure(t *testing.T) {
	cause := errors.New("Requested format is not available")
	adapter := &YTDLP{Runner: &fakeRunner{err: cause}, Binary: "downloader"}
	err := adapter.Download(t.Context(), "https://x.com/i/status/123", Request{SourceID: "1001", Position: 1, Metadata: `{"id":"1001","formats":[{}]}`}, filepath.Join(t.TempDir(), "source.mp4"), func(int) error { return nil })
	var failure *Failure
	if !errors.As(err, &failure) || !strings.Contains(failure.Message, "1080p") || !errors.Is(err, cause) {
		t.Fatalf("lost useful format error: %v", err)
	}
}

type scriptRunner struct {
	commands []recordedCommand
	answer   func(context.Context, io.Writer, string, []string) error
}

func (r *scriptRunner) Run(ctx context.Context, out io.Writer, program string, args ...string) error {
	r.commands = append(r.commands, recordedCommand{program, slices.Clone(args)})
	return r.answer(ctx, out, program, args)
}

func TestSavedMetadataCannotTriggerImplicitExtractionAndIsRemoved(t *testing.T) {
	var snapshotPath string
	runner := &scriptRunner{answer: func(ctx context.Context, out io.Writer, program string, args []string) error {
		index := slices.Index(args, "--load-info-json")
		if index < 0 {
			t.Fatal("download extracted the post")
		}
		snapshotPath = args[index+1]
		data, err := os.ReadFile(snapshotPath)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "webpage_url") {
			t.Fatal("yt-dlp can silently re-extract on unrelated errors")
		}
		info, err := os.Stat(snapshotPath)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("metadata is not private")
		}
		_, err = io.WriteString(out, "download:100%\n")
		return err
	}}
	adapter := &YTDLP{Runner: runner, Binary: "yt-dlp"}
	req := Request{SourceID: "1001", Position: 1, Metadata: `{"id":"1001","webpage_url":"https://x.com/i/status/123","formats":[{}]}`}
	if err := adapter.Download(t.Context(), "https://x.com/i/status/123", req, filepath.Join(t.TempDir(), "source.mp4"), func(int) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if len(runner.commands) != 1 {
		t.Fatal("repeated extraction")
	}
	if _, err := os.Stat(snapshotPath); !os.IsNotExist(err) {
		t.Fatal("metadata file was retained")
	}
}

func TestExpiredURLsRefreshOnceAndRetainSourceIdentity(t *testing.T) {
	for _, test := range []struct {
		name, failure string
		changed       bool
		wantCommands  int
	}{
		{"expired", "HTTP Error 403: Forbidden", false, 3},
		{"gone", "HTTP Error 410: Gone", false, 3},
		{"changed", "HTTP Error 403: Forbidden", true, 2},
		{"network failure", "connection reset", false, 1},
		{"format unavailable", "Requested format is not available", false, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			downloads := 0
			runner := &scriptRunner{answer: func(ctx context.Context, out io.Writer, program string, args []string) error {
				if slices.Contains(args, "--dump-single-json") {
					id := "1001"
					if test.changed {
						id = "different"
					}
					_, err := io.WriteString(out, `{"id":"`+id+`","duration":8,"formats":[{}]}`)
					return err
				}
				downloads++
				if downloads == 1 {
					return errors.New(test.failure)
				}
				return nil
			}}
			adapter := &YTDLP{Runner: runner, Binary: "yt-dlp"}
			req := Request{SourceID: "1001", Position: 1, Format: "mp4", Metadata: `{"id":"1001","formats":[{}]}`}
			err := adapter.Download(t.Context(), "https://x.com/i/status/123", req, filepath.Join(t.TempDir(), "source.mp4"), func(int) error { return nil })
			if len(runner.commands) != test.wantCommands {
				t.Fatalf("got %d commands, want %d", len(runner.commands), test.wantCommands)
			}
			if (err == nil) != (test.wantCommands == 3) {
				t.Fatalf("unexpected outcome: %v", err)
			}
		})
	}
}

func TestCancelledDownloadDoesNotRefreshMetadata(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	runner := &scriptRunner{answer: func(context.Context, io.Writer, string, []string) error {
		cancel()
		return errors.New("HTTP Error 403")
	}}
	adapter := &YTDLP{Runner: runner, Binary: "yt-dlp"}
	err := adapter.Download(ctx, "https://x.com/i/status/123", Request{SourceID: "1001", Position: 1, Metadata: `{"id":"1001","formats":[{}]}`}, filepath.Join(t.TempDir(), "source.mp4"), func(int) error { return nil })
	if err == nil || len(runner.commands) != 1 {
		t.Fatal("cancelled work re-extracted")
	}
}

func TestMP4ContainerAndCodecValidation(t *testing.T) {
	for _, test := range []struct {
		name              string
		info              Info
		container, codecs bool
	}{
		{"MP4 H264 AAC", Info{Container: "mov,mp4,m4a,3gp,3g2,mj2", Brand: "isom", VideoCodec: "h264", AudioCodecs: []string{"aac"}}, true, true},
		{"silent MP4", Info{Container: "mp4", VideoCodec: "h264"}, true, true},
		{"3GP", Info{Container: "mov,mp4,m4a,3gp,3g2,mj2", Brand: "3gp6", VideoCodec: "h264"}, false, true},
		{"ambiguous MOV family", Info{Container: "mov,mp4,m4a,3gp,3g2,mj2", VideoCodec: "h264"}, false, true},
		{"QuickTime", Info{Container: "mov,mp4,m4a,3gp,3g2,mj2", Brand: "qt  ", VideoCodec: "h264"}, false, true},
		{"transport stream", Info{Container: "mpegts", VideoCodec: "h264", AudioCodecs: []string{"aac"}}, false, true},
		{"unsupported video", Info{Container: "mp4", VideoCodec: "vp9"}, true, false},
		{"unsupported audio", Info{Container: "mp4", VideoCodec: "h264", AudioCodecs: []string{"opus"}}, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.info.MP4Container() != test.container || test.info.MP4Codecs() != test.codecs {
				t.Fatal("incorrect media classification")
			}
		})
	}
	runner := &fakeRunner{}
	if err := (&FFmpeg{Runner: runner, Binary: "ffmpeg"}).MP4(t.Context(), "source", "result.mp4"); err != nil {
		t.Fatal(err)
	}
	args := runner.commands[0].args
	i := slices.Index(args, "-c")
	if i < 0 || args[i+1] != "copy" {
		t.Fatal("MP4 remux re-encodes")
	}
}

func TestInvalidOrUnresolvedSnapshotNeverStartsExtraction(t *testing.T) {
	for _, snapshot := range []string{
		`{"id":"other","formats":[{}]}`,
		`{"id":"1001","_type":"url","url":"https://x.com/i/status/456","formats":[{}]}`,
		`{"id":"1001","formats":[]}`,
		`{broken`,
	} {
		runner := &fakeRunner{}
		adapter := &YTDLP{Runner: runner, Binary: "yt-dlp"}
		err := adapter.Download(t.Context(), "https://x.com/i/status/123", Request{SourceID: "1001", Position: 1, Metadata: snapshot}, filepath.Join(t.TempDir(), "source.mp4"), func(int) error { return nil })
		if err == nil || len(runner.commands) != 0 {
			t.Fatal("invalid snapshot started a tool")
		}
	}
}

func TestRepeatedExpiryFailsAfterOneRefresh(t *testing.T) {
	runner := &scriptRunner{answer: func(ctx context.Context, out io.Writer, program string, args []string) error {
		if slices.Contains(args, "--dump-single-json") {
			_, err := io.WriteString(out, `{"id":"1001","formats":[{}]}`)
			return err
		}
		return errors.New("HTTP Error 403: Forbidden")
	}}
	adapter := &YTDLP{Runner: runner, Binary: "yt-dlp"}
	err := adapter.Download(t.Context(), "https://x.com/i/status/123", Request{SourceID: "1001", Position: 1, Format: "mp4", Metadata: `{"id":"1001","formats":[{}]}`}, filepath.Join(t.TempDir(), "source.mp4"), func(int) error { return nil })
	if err == nil || len(runner.commands) != 3 {
		t.Fatal("expiry refresh is not bounded")
	}
}
