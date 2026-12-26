package media

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

var postPath = regexp.MustCompile(`^/(?:[A-Za-z0-9_]{1,15}/status|i/status|i/web/status)/([0-9]{1,20})/?$`)

func PostURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Opaque != "" {
		return "", errors.New("Paste an HTTPS link to an X or Twitter post.")
	}
	switch strings.ToLower(u.Host) {
	case "x.com", "www.x.com", "twitter.com", "www.twitter.com", "mobile.twitter.com":
	default:
		return "", errors.New("Paste a post link from x.com or twitter.com.")
	}
	match := postPath.FindStringSubmatch(u.EscapedPath())
	if match == nil {
		return "", errors.New("That link does not point to an individual post.")
	}
	return "https://x.com/i/status/" + match[1], nil
}
