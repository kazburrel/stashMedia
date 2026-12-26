package media

import "testing"

func TestDiscoveryPreservesAllVideoAndGIFItems(t *testing.T) {
	entries, err := parseEntries([]byte(`{"entries":[{"id":"1001","title":"Video","duration":60,"thumbnail":"https://pbs.twimg.com/ext_tw_video_thumb/1001/a.jpg","formats":[{"url":"https://video.twimg.com/ext_tw_video/1001/a.mp4","vcodec":"avc1"}]},{"id":"1002","title":"GIF","formats":[{"url":"https://video.twimg.com/tweet_video/1002.mp4"}],"thumbnails":[{"url":"https://pbs.twimg.com/tweet_video_thumb/1002.jpg"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].SourceID != "1001" || entries[0].Position != 1 || entries[0].DurationMS != 60000 || entries[1].Position != 2 || entries[1].Kind != "gif" {
		t.Fatalf("unexpected entries: %+v", entries)
	}
}

func TestDiscoveryRejectsUnsupportedOrAmbiguousResults(t *testing.T) {
	for _, data := range []string{
		`{}`, `{"entries":[]}`, `{"id":"bad/path","formats":[{}]}`,
		`{"entries":[{"id":"1","formats":[{}]},{"id":"1","formats":[{}]}]}`,
		`{"id":"1","formats":[{"vcodec":"none"}]}`,
		`{"id":"1","duration":-1,"formats":[{}]}`,
		`{"id":"1","duration":999999999999,"formats":[{}]}`,
	} {
		if _, err := parseEntries([]byte(data)); err == nil {
			t.Fatalf("accepted unsupported metadata %s", data)
		}
	}
}

func TestThumbnailsCannotPointAtOtherServices(t *testing.T) {
	for _, raw := range []string{"http://pbs.twimg.com/x.jpg", "https://127.0.0.1/a", "https://pbs.twimg.com.evil.test/x", "https://user@pbs.twimg.com/a", "https://pbs.twimg.com:443/a"} {
		if publicThumbnail(raw) != "" {
			t.Fatalf("accepted %s", raw)
		}
	}
}

func TestOutputAndTrimValidation(t *testing.T) {
	valid := []Request{{Format: "mp4"}, {Format: "gif", StartMS: 45000, EndMS: 75000}, {Format: "gif", StartMS: 0, EndMS: 1000}}
	for _, request := range valid {
		if err := request.Validate(90000); err != nil {
			t.Fatalf("rejected %+v: %v", request, err)
		}
	}
	invalid := []Request{{Format: "webm"}, {Format: "mp4", StartMS: 1000}, {Format: "gif", StartMS: -1, EndMS: 1000}, {Format: "gif", StartMS: 0, EndMS: 30001}, {Format: "gif", StartMS: 10000, EndMS: 5000}, {Format: "gif", StartMS: 80000, EndMS: 95000}}
	for _, request := range invalid {
		if err := request.Validate(90000); err == nil {
			t.Fatalf("accepted %+v", request)
		}
	}
	if err := (Request{Format: "mp4"}).Validate(MaxSourceMS + 1); err == nil {
		t.Fatal("accepted an oversized source duration")
	}
}
