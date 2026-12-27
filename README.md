# StashMedia

A Laravel Go + Inertia + Vue application for authorised downloads from public X posts. Inspect a post, preview its attachments, choose MP4 quality or a GIF preset, trim GIF clips, and save individual results or a ZIP. yt-dlp performs anonymous extraction; no X account credentials or API key are collected.

## Local development

Requires Go 1.27+, Node 22.18+ or 24.11+, PostgreSQL, yt-dlp, FFmpeg and FFprobe.

```sh
cd ~/stashmedia
export PATH="$HOME/Library/Application Support/Herd/config/nvm/versions/node/v24.22.0/bin:/usr/bin:$PATH"
/opt/homebrew/bin/brew install yt-dlp ffmpeg
npm ci
go mod download
laravel migrate
npm run dev
```

Start PostgreSQL first. This renamed workspace retains the existing `xgif` database and session cookie. For a new installation, copy `.env.example`, set `DATABASE_URL`, create the database and run `laravel key:generate`. Do not replace your local database with a production connection when testing.

Visit http://localhost:8000. Air runs the server, two media jobs and a dedicated inspection worker; the scheduler and Vite run alongside them. Restart `npm run dev` after package-script changes. This Mac needs native `/opt/homebrew/bin` media tools; its old `/usr/local/bin/ffmpeg` and FFprobe are incompatible. Set `YTDLP_BINARY`, `FFMPEG_BINARY` and `FFPROBE_BINARY` to your installations.

## Pipeline and responsibilities

Handlers validate HTTP input, check ownership, verify protected submissions and delegate. `downloads.Service` coordinates submissions and selections; `actions/` owns persistent state, admission limits, progress, cancellation and expiry. Serializable jobs dispatch inspection and independent per-item processing. The media package has no HTTP or Laravel imports.

| Component | Responsibility |
| --- | --- |
| `seo` | Shared public copy, canonical metadata, initial HTML, sitemap and indexing policy |
| `recaptcha.Verifier` | Bounded Google verification with an injected HTTP client and atomic replay claim |
| `media.YTDLP` | Inspection, private metadata snapshots and selected-source downloads |
| `media.Processor` | Ordered validation, probing and output policy |
| `media/quality.go` | Trusted rendition selection, estimates, resolution limits and GIF presets |
| `media.FFmpeg` | Probing, stream-copy remuxing, compression and bounded GIF passes |
| `adapters/conversions.Limited` | One shared heavy-conversion slot across worker processes |
| `artifacts.Local` | Private local workspaces and results |
| `artifacts.Persistent` | Local scratch plus streamed publication to an attached private storage disk |
| `downloads.Archive` | Streaming, uncompressed ZIP entries without a retained ZIP file |
| `responses.File` | Seekable delivery, HTTP ranges and private browser revalidation |
| `services.New` | Explicit construction and dependency wiring |

Initial yt-dlp metadata is kept privately with each media item until expiry. The normal path extracts a post once, then uses `--load-info-json` for each selected item. A missing legacy snapshot triggers inspection. An expired-URL error permits one fresh extraction and one retry for that item; cancellation, format errors and ordinary network failures do not trigger extraction. yt-dlp's implicit URL fallback is removed from the transient snapshot so refreshes stay explicit. Temporary JSON files are mode 0600 and removed after use.

## Quality and resource limits

MP4 choices are Original, 1080p, 720p, 480p and 360p where supported. Resolution labels describe the shorter edge, so a portrait 720p rendition is typically 720 × 1280. Choices are derived from stored extractor metadata and checked again on the backend; client-provided dimensions, estimates or source URLs are never used.

Original selects the best supported source without re-encoding. Sources outside the decoding/size policy make Original unavailable rather than silently calling a smaller rendition “original”. Numeric choices prefer an existing native rendition; otherwise the nearest suitable larger source is downloaded and compressed. No output is enlarged. An available combined audio/video source is preferred; separate available audio can be stream-copy merged by yt-dlp. Compatible H.264 MP4 is renamed directly. Another compatible container is remuxed with `-c copy`. Numeric compression uses H.264 CRF 25, `veryfast`, one codec/filter thread, AAC at 96 kbit/s and fast-start MP4. Unsupported original codecs receive an actionable error instead of an unexpected transcode.

Source file sizes, approximate sizes and bitrate-derived estimates are labelled **estimated**. A transcoded file has no promised size before processing. Ready items show actual byte count and dimensions. Individual video choices can be applied to all checked videos when that quality is supported by every selected video. ZIPs contain the completed selected outputs, preserving their individual formats and qualities.

GIF presets fit these bounds without upscaling:

| Preset | Bounding box | Frame rate | Palette colours |
| --- | ---: | ---: | ---: |
| Small | 320 × 480 | 8 fps | 64 |
| Balanced | 480 × 720 | 12 fps | 128 |
| High | 640 × 960 | 15 fps | 192 |

GIF output is silent, looped and limited to a selected clip of 30 seconds. Palette generation and GIF encoding use separate passes, avoiding the old split graph's full-clip frame buffering. Palette files are deleted even on failure. GIF limits remain 50 MiB; sources remain ten minutes and 100 MiB; each attempt has a 170 MiB working-directory cap. Decoding is bounded to one video stream, dimensions at most 1920 per axis and 2,073,600 pixels, including portrait sources. Two media jobs can run globally, configurable down to one with `MEDIA_PROCESSING_SLOTS=1`; heavy conversion is always serialised separately. Inspection has its own worker/slot, so it can proceed during conversion.

Processing uses files and streams rather than loading a video into Go memory. Cooperative application limits supplement the host's CPU, memory and disk limits; they are not a hard RSS guarantee. On a 512 MiB Cloud worker, begin with one media worker and one processing slot, inspect peak memory/disk metrics, and increase capacity if needed. Do not enable Node SSR on that worker.

Each item has independent progress, failure and cancellation. A retry has a new run ID, isolating old workers. Cancellation propagates into tools and bucket publication. Partial batches retain ready outputs. Files and request metadata expire 24 hours after submission; the scheduler prunes every five minutes and detects interrupted jobs. `laravel downloads:prune` runs this manually. Admission controls retain three open posts per session, twenty globally, twenty outstanding items and a 2 GiB logical storage budget. With persistent storage, that budget covers bucket results; scratch is removed immediately after publication.

Preview and save use the same private URL. A matching ETag returns 304 without resending the file body, after ownership and expiry checks. Video supports range requests. A metadata-only video preview will still require the remaining bytes when saving. Caching depends on browser behaviour and available cache space; a hard refresh or cache eviction can require another transfer.

## SEO and initial HTML

Public entry points are `/`, `/twitter-video-downloader` and `/twitter-gif-downloader`. Each has unique useful copy, a guide, FAQs, semantic headings and links to the other guides. They all reuse the downloader; no alternate extraction implementation exists.

Go's head package renders titles, descriptions, canonical URLs, Open Graph and Twitter Card tags into the initial response. `APP_URL` supplies the canonical origin, sitemap origin and sharing image URL. Tracking query parameters do not become canonical URLs. `/sitemap.xml` includes only these three public pages; `/robots.txt` excludes private workflows. Private pages, files and archives also receive `X-Robots-Tag: noindex, nofollow, noarchive` while retaining session ownership and expiry enforcement. Robots rules are not an access-control mechanism.

Rather than add an Inertia SSR Node process, the root Go template renders the same shared guide/FAQ content before the JavaScript app starts. Vue replaces that initial fallback with the matching interactive page and copy. This works for visitors and crawlers alike, without user-agent detection or hidden crawler-only content. With JavaScript disabled the guide and metadata remain readable; processing requires JavaScript. The installed Vue adapter predates Inertia's `serverHead` option, so `ServerHead.vue` bridges the server's keyed tags through Inertia's existing `<Head>` manager during navigation, leaving static charset/viewport tags intact. System fonts, lazy thumbnails, metadata-only video preload, stable preview aspect ratios and visible keyboard focus avoid additional network dependencies and improve mobile behaviour.

### Google Search Console

1. Set `APP_URL` to the final HTTPS primary domain and redeploy. Configure redirects for alternate domains at the hosting edge.
2. Add a property in [Search Console](https://search.google.com/search-console). For a custom domain you control, use a Domain property and the DNS TXT verification record Google provides. Keep that record. For a `.laravel.cloud` URL where you do not control parent DNS, use a URL-prefix property and an offered verification method, such as uploading Google's verification file to `public/` and redeploying. See [Google's ownership guide](https://support.google.com/webmasters/answer/9008080?hl=en).
3. Open `/robots.txt` and `/sitemap.xml` on the live primary origin. Submit `sitemap.xml` in Search Console's Sitemaps section. The [sitemap guide](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap) explains discovery and processing.
4. Use URL Inspection and its live test for each public page. Check rendered text, canonical URL and mobile accessibility, then request indexing. Monitor Page Indexing, Core Web Vitals and search queries; a sitemap does not guarantee indexing or rankings.
5. Never submit private result URLs or generated media as public pages. Review privacy and copyright information before a public release.

## reCAPTCHA v3 — disabled by default

```dotenv
RECAPTCHA_ENABLED=false
RECAPTCHA_SITE_KEY=
RECAPTCHA_SECRET_KEY=
RECAPTCHA_MIN_SCORE=0.5
RECAPTCHA_HOSTNAMES=
```

No actual keys are committed or supplied. When disabled, the composable does not load Google scripts and the backend does not claim tokens or call Google. Existing submission behaviour remains available subject to the production release gate and existing rate limits.

To enable later, register **v3** keys in [Google's reCAPTCHA admin console](https://www.google.com/recaptcha/admin/create), allow the intended domains, add the public key and secret to Cloud environment settings, then explicitly set `RECAPTCHA_ENABLED=true` and redeploy. `RECAPTCHA_HOSTNAMES` defaults to `APP_URL`'s hostname; use a comma-separated list only if multiple approved hostnames are needed. Do not include schemes or ports. Keep the secret server-side and out of `VITE_*` variables. Do not enable verification with placeholder keys.

`useRecaptcha` generates a fresh token at submission time for `inspect`, `process` or `report`; navigation, previews and polling never execute verification. The verifier checks success, action, exact approved hostname, two-minute age with a small clock-skew allowance, a finite score at or above the threshold and provider error codes. Missing tokens, replays, bad configuration and Google outages fail closed. A shared atomic cache claim stores only a SHA-256 token digest for two minutes, including on a rejected attempt. Tokens are neither logged nor flashed as old form input. Retry always obtains a fresh token. Use a shared database/Redis cache in production; memory caches do not coordinate multiple processes.

The default Google badge remains visible after the script loads, and forms show the Google privacy/terms notice. The privacy page describes the optional processing. See Google's [v3 guide](https://developers.google.com/recaptcha/docs/v3) and [server verification documentation](https://developers.google.com/recaptcha/docs/verify). These are risk scores, not proof that a request is human; retain rate limits and quotas.

## Laravel Cloud deployment

These code changes do not modify an existing Cloud environment or enable reCAPTCHA automatically.

Build commands:

```sh
npm ci
npm run build
go build -o app .
```

Deploy command:

```sh
./app migrate --force
```

The forward migration adds quality, preset, option-cache and actual-dimension fields to media items. Restart all workers with the new binary. Keep `INERTIA_SSR=false`, `APP_ENV=production` and `APP_DEBUG=false`. Cloud supplies its own `APP_KEY`; do not reuse the local key. Set `APP_URL` to the live HTTPS origin and attach PostgreSQL. Keep `SESSION_DRIVER=database`, `CACHE_STORE=database` and the existing database queue connection unless deliberately configuring another shared backend.

Add two custom worker commands:

```sh
./app queue:work --queue=inspections --concurrency=1 --sleep=1
./app queue:work --queue=media,default --concurrency=1 --sleep=1
```

Set `MEDIA_PROCESSING_SLOTS=1` on a 512 MiB deployment. Enable the Cloud scheduler so it runs the app's scheduled prune task. Configure shutdown grace longer than active jobs require. The `default` queue drains older jobs; new jobs use named inspection/media queues. Queue-start logs report `queue_wait_ms` until a slot is acquired, stage logs report tool elapsed time, and completion logs distinguish processing from submission-to-ready time (which includes user selection time). Browser transfer time is separate.

Install runtime-compatible yt-dlp, FFmpeg and FFprobe on app and worker instances. Cloud's [build add-ons](https://laravel.com/cloud/docs/build-add-ons) can supply FFmpeg where included in your plan. Check `yt-dlp --version`, `ffmpeg -version`, `ffprobe -version` and the `libx264`/AAC encoders in the deployed image. Set binary variables to Linux paths, not this Mac's Homebrew paths. Pin and update tool versions through your build/image process.

Attach a **private** Cloud Object Storage bucket under a disk name such as `media`, then set `MEDIA_DISK=media` on both app and worker clusters. Do not expose a public bucket domain. Laravel injects the attached disk configuration; no new SDK dependency is needed. The persistent adapter streams completed files to the bucket before marking them ready, removes scratch, and serves seekable streams through authenticated handlers. Configure a bucket lifecycle as an orphan-cleanup backstop in addition to the scheduled application cleanup. Before starting work, that worker also removes private scratch attempts older than fifteen minutes, beyond the four-minute job deadline, so interrupted local work is reclaimed on its own host. Leaving `MEDIA_DISK` empty retains local storage, suitable for local development, not multi-instance Cloud production.

Cloud [filesystems](https://laravel.com/cloud/docs/environments#filesystem) are unshared and ephemeral; a 512 MiB instance has about 256 MiB ephemeral disk under the documented allocation. Retaining multiple completed videos there can exhaust it. Private bucket storage plus a single working attempt keeps retained results off that disk. Monitor scratch use, memory, CPU, queue wait and bucket lifecycle behaviour with authorised test media before increasing concurrency. Live bucket credentials and Google keys are required for final provider smoke tests; they are not needed by offline automated tests.

## Tests and verification

```sh
go test -race ./media ./artifacts ./downloads ./jobs ./responses ./recaptcha ./seo ./adapters/conversions
STASHMEDIA_TOOL_TESTS=1 go test ./media -run 'TestPipelineWithAuthorised|TestRealQuality' -count=1 -v
go test ./...
go vet ./...
npm run types:check
npm run check
npm run build
```

Core policy, pipeline, SEO HTTP, provider-verification, persistent-storage, range/cache, ZIP and conversion-slot tests run without PostgreSQL. Storage tests use a fake private disk; verification tests use an injected fake HTTP transport and no Google requests. Database feature tests require access to PostgreSQL and cover private ownership, declarations, transactional bulk selections, unsupported qualities, CAPTCHA queue guards, independent jobs, cancellation, reports and expiry. They remain enabled, not skipped to hide database failures.

Real-tool tests generate original silent test videos, including a silent AAC stream to check audio retention. They exercise native MP4, remuxing, GIF passes and 720p-to-360p compression without fetching X media. One local fixture run retained 1,395,411 bytes at original 1280 × 720 with no encoder and produced a 136,076-byte 640 × 360 MP4 with AAC after compression, using one extraction across the two outputs. These are fixture results, not promised file sizes or live X/network benchmarks. No production Google keys, remote bucket or live Cloud metrics are exercised by those tests.

## Privacy, reports and public release

The footer links to privacy, copyright, terms and `/report`. Reports are private records retained for 30 days, not emails. Review the latest fifty with `laravel misuse:reports`. Configure an operator review process and log retention before release. Application logs can include source URLs and job details; do not enable request-body or token logging.

`PUBLIC_DOWNLOADS_ENABLED=false` remains the production default. Before enabling public downloads, verify current X terms and the exact extraction method, required permissions, copyright and privacy obligations. An owner's permission alone does not establish platform-access compliance. Keep HTTPS and secure cookies enabled. Accounts, other platforms and native iPhone share-sheet integration remain outside this iteration.
