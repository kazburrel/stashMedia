package media

import "testing"

func TestPostURLNormalizesSupportedLinks(t *testing.T) {
	for _, input := range []string{
		"https://x.com/example/status/123456?s=20",
		" https://twitter.com/example/status/123456 ",
		"https://mobile.twitter.com/example/status/123456/",
		"https://www.x.com/i/status/123456#video",
		"https://x.com/i/web/status/123456",
	} {
		t.Run(input, func(t *testing.T) {
			got, err := PostURL(input)
			if err != nil || got != "https://x.com/i/status/123456" {
				t.Fatalf("PostURL(%q) = %q, %v", input, got, err)
			}
		})
	}
}

func TestPostURLRejectsUntrustedAndUnsupportedLinks(t *testing.T) {
	for _, input := range []string{
		"", "http://x.com/example/status/123", "https://x.com", "https://x.com/example",
		"https://x.com.evil.test/example/status/123", "https://x.com@127.0.0.1/example/status/123",
		"https://user@x.com/example/status/123", "https://x.com:443/example/status/123",
		"https://127.0.0.1/example/status/123", "file:///etc/passwd", "--exec=touch /tmp/bad",
		"https://x.com/example/status/no-id", "https://x.com/example/status/123/video/1",
		"https://x.com/example/status/123/../../settings", "https://x.com/example/status/12%33",
	} {
		t.Run(input, func(t *testing.T) {
			if got, err := PostURL(input); err == nil {
				t.Fatalf("accepted %q as %q", input, got)
			}
		})
	}
}
