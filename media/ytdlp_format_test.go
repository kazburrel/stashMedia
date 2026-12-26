package media

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSourceFormatSelectionWithOfflineMetadata(t *testing.T) {
	binary := ""
	for _, candidate := range []string{os.Getenv("YTDLP_BINARY"), "yt-dlp", "/opt/homebrew/bin/yt-dlp"} {
		if candidate == "" {
			continue
		}
		if path, err := exec.LookPath(candidate); err == nil {
			binary = path
			break
		}
	}
	if binary == "" {
		t.Skip("optional offline yt-dlp integration test: binary not installed")
	}
	format := func(id string, height int, video, audio string) map[string]any {
		value := map[string]any{"format_id": id, "url": "https://media.example.invalid/" + id + ".mp4", "ext": "mp4", "protocol": "https", "vcodec": video, "acodec": audio}
		if height > 0 {
			value["height"] = height
			value["width"] = height * 16 / 9
		}
		return value
	}
	for _, test := range []struct {
		name    string
		formats []map[string]any
		want    string
	}{
		{"silent GIF", []map[string]any{format("silent", 480, "avc1", "none")}, "silent"},
		{"unknown height", []map[string]any{format("unknown", 0, "avc1", "none")}, "unknown"},
		{"prefer 720p", []map[string]any{format("hd", 1080, "avc1", "mp4a"), format("small", 720, "avc1", "mp4a")}, "small"},
		{"1080p fallback", []map[string]any{format("hd", 1080, "avc1", "mp4a")}, "hd"},
		{"reject audio only", []map[string]any{format("audio", 0, "none", "mp4a")}, ""},
		{"reject known 4K", []map[string]any{format("large", 2160, "avc1", "mp4a")}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			info := map[string]any{"id": "fixture", "title": "Offline selector fixture", "extractor": "generic", "webpage_url": "https://example.invalid/post", "formats": test.formats}
			data, err := json.Marshal(info)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "fixture.info.json")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, binary, "--ignore-config", "--no-cache-dir", "--simulate", "--skip-download", "--no-check-formats", "--load-info-json", path, "-f", sourceFormatSelector, "-S", "proto", "--print", "format_id")
			output, err := command.CombinedOutput()
			if test.want == "" {
				if err == nil || !strings.Contains(string(output), "Requested format is not available") {
					t.Fatalf("unsupported stream was not rejected: %v, %s", err, output)
				}
				return
			}
			if err != nil || strings.TrimSpace(string(output)) != test.want {
				t.Fatalf("selected %q, want %q: %v", output, test.want, err)
			}
		})
	}
}
