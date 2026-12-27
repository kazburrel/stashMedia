package seo

import "strings"

type Section struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}
type Page struct {
	Path        string    `json:"path"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Heading     string    `json:"heading"`
	Intro       string    `json:"intro"`
	Sections    []Section `json:"sections"`
	FAQs        []Section `json:"faqs"`
}

var pages = []Page{
	{Path: "/", Title: "Twitter / X Video & GIF Downloader", Description: "Download videos and GIFs from public X posts you are authorised to save. Preview attachments, choose MP4 quality or GIF size, trim clips and export a ZIP.", Heading: "Twitter / X video and GIF downloader", Intro: "Paste a public X post URL, preview its media and choose what to save. Download a video as MP4 or turn a short clip into an animated GIF.", Sections: []Section{
		{"How to download media from X", "Copy the link to a public post using X’s Share menu. Paste it into the downloader, confirm you have permission, and select the attachments. Choose MP4 quality or a GIF preset, then process your selection. Save each completed file or download the checked results as a ZIP."},
		{"Choose the format that fits", "MP4 keeps video playback and available audio with a smaller file than most GIFs. Animated GIF is useful for short, silent loops. Use a lower MP4 resolution or the Small GIF preset when storage or mobile data is limited."},
		{"Save on mobile", "On iPhone or Android, open this page in your browser and paste the post link. Use the Download button on a completed result, then find the file in your browser’s downloads or Files app. Browser and device settings determine whether a file opens or saves."},
	}, FAQs: []Section{
		{"Do I need an X account?", "No X password, cookies or API key are requested. The downloader accesses public posts anonymously; private or login-only posts are unsupported."},
		{"Can I download several attachments?", "You can select up to eight detected video or GIF attachments and choose an output for each. Completed files stay available when another selected item fails."},
		{"How long are results available?", "Results expire 24 hours after submission. Save the files to your device before expiry. Download only media you own or have permission to save."},
	}},
	{Path: "/twitter-video-downloader", Title: "Twitter Video Downloader — Save X Videos as MP4", Description: "Save authorised X videos as MP4. Compare available resolutions, choose original quality or smaller 1080p, 720p, 480p and 360p files, and download selected videos.", Heading: "Download Twitter / X videos as MP4", Intro: "Keep available audio and choose a video size that suits your screen. The downloader prefers X’s existing video renditions so a smaller download does not need an extra conversion.", Sections: []Section{
		{"Save an X video in three steps", "Open a public video post, copy its post link, and paste it below. Select the video attachments and choose MP4. Pick an available quality, process your choices, then save the finished MP4 or export selected files together."},
		{"Original quality or a smaller resolution?", "Original uses the best supported source within the processing limits without re-encoding. 1080p suits a large screen; 720p is often a useful mobile compromise. 480p and 360p can reduce data usage. Options depend on source dimensions, and the downloader never enlarges a video."},
		{"Understand file-size estimates", "A source may supply a file size or bitrate-based estimate. Estimates are labelled and can differ from the final file, especially for segmented streams. A compressed file’s size is shown after processing rather than promised in advance."},
	}, FAQs: []Section{
		{"Does an MP4 download keep audio?", "Available audio is preserved. A source posted as a silent animation remains silent. When compression is required, video and audio are encoded into a browser-friendly MP4."},
		{"Why is a quality option missing?", "A low-resolution source cannot produce a sharper higher-resolution copy. Unsupported sizes and sources above the processing limits are not offered."},
		{"Can I trim an MP4 here?", "Trim controls apply to GIF output. MP4 downloads preserve the full source duration within the ten-minute and 100 MiB source limits."},
	}},
	{Path: "/twitter-gif-downloader", Title: "Twitter GIF Downloader — Save X GIFs or Make a GIF", Description: "Save authorised Twitter / X animations as MP4 or GIF. Trim up to 30 seconds and choose Small, Balanced or High GIF presets without enlarging the source.", Heading: "Download Twitter / X GIFs and short loops", Intro: "X often delivers an animated GIF as a silent video. Keep that compact MP4 or create a true .gif file for an app that needs an animated image.", Sections: []Section{
		{"Save a GIF from an X post", "Copy the public post URL and paste it below. Select the animation and choose Animated GIF. Set a start and end time, select a preset, and process the clip. The result preview is the completed GIF you can save to your device."},
		{"Trim before creating a GIF", "Choose only the moment you need. GIF clips can be up to 30 seconds, but shorter loops usually load faster and are easier to share. End times must fit the source; GIF output does not include audio."},
		{"Pick a GIF preset", "Small uses fewer frames, colours and pixels for compact loops. Balanced is the default for everyday sharing. High keeps more detail and motion at a larger file size. Presets fit the source’s aspect ratio without upscaling, and GIF files must remain below 50 MiB."},
	}, FAQs: []Section{
		{"Why does a Twitter GIF download as MP4?", "X commonly stores animations as video for efficient playback. Choose MP4 to retain that representation or Animated GIF to convert the selected clip."},
		{"Why can a GIF be larger than the video?", "GIF compression is less efficient for detailed moving images. Shorten the clip or choose Small. If your destination accepts video, MP4 is often the smaller choice."},
		{"Can I download a GIF on iPhone?", "Yes. Open the completed file’s Download link in your browser and save it through the device’s download or sharing controls. The exact destination depends on iOS and browser settings."},
	}},
}

func PublicPages() []Page { return append([]Page(nil), pages...) }
func Find(path string) (Page, bool) {
	for _, page := range pages {
		if page.Path == path {
			return page, true
		}
	}
	return Page{}, false
}
func BaseURL(raw string) string { return strings.TrimRight(raw, "/") }
