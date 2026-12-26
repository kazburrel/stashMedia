# StashMedia

An X video and GIF downloader built with official Laravel Go, Vue 3 and Inertia. Inspect a public post, select media, choose MP4 or GIF per item, trim GIF clips, and download individual files or a ZIP. Anonymous extraction uses yt-dlp; no X credentials or API key are collected. Public accessibility does not establish copyright permission or compliance with X's access terms.

## Run locally

Requirements: Go 1.27+, Node 22.18+ or 24.11+, PostgreSQL, yt-dlp, FFmpeg and FFprobe.

```sh
cd ~/stashmedia
export PATH="$HOME/Library/Application Support/Herd/config/nvm/versions/node/v24.22.0/bin:/usr/bin:$PATH"
/opt/homebrew/bin/brew install yt-dlp ffmpeg
go mod download
npm ci
laravel migrate
npm run dev
```

Start PostgreSQL in Postgres.app first. This renamed workspace retains its existing `xgif` database and session cookie. Fresh installations can use `createdb stashmedia` and the connection in `.env.example`; set the PostgreSQL username to match your local server. On a fresh clone, copy `.env.example` to `.env` and run `laravel key:generate`.

Visit http://localhost:8000. The development command runs the server, two media workers, one dedicated inspection worker, the scheduler and Vite. Both workers poll every second. Server and worker code reload through Air using `.air.toml`, `.air.queue.toml` and `.air.inspections.toml`. Restart the development command after changing its package scripts.

This Mac's existing `/usr/local/bin/ffmpeg` and FFprobe are incompatible binaries. The local `.env` points to native `/opt/homebrew/bin` executables. Change `YTDLP_BINARY`, `FFMPEG_BINARY` and `FFPROBE_BINARY` if your installations are elsewhere. The homepage identifies missing tools.

## Supported flow and limits

- One public X / Twitter post per request, with up to eight detected video/GIF entries. Thumbnails appear before full media downloads. Extractor results may include media surfaced from quoted or embedded content; review the individual previews and save only authorised items.
- An ownership/permission declaration is required for each submitted URL. Private posts, authentication gates, credential imports and cookies are unsupported.
- Select individual items or all items. Choose original MP4 or animated GIF per item. GIF start/end fields use seconds; sources remain limited even when only a short segment is requested.
- Source limits: ten minutes and 100 MiB. yt-dlp accepts silent video streams and unknown height metadata, prefers up to 720p, and falls back to 1080p when necessary. Direct HTTPS streams are preferred. FFprobe checks actual dimensions, duration, container and codecs after downloading. Compatible H.264 MP4 files are renamed directly; H.264 sources with AAC/MP3 audio in another container are remuxed without re-encoding. Unsupported MP4 codecs fail with an actionable message. GIF limits: 30 seconds, 12 fps, a generated palette within 480 × 720 pixels, and 50 MiB. MP4 output retains original audio when present; GIF output is silent.
- Initial yt-dlp extraction metadata is retained privately with each item until expiry. Selected items download from that snapshot using `--load-info-json`; no second post inspection runs on the normal path. Missing legacy snapshots are inspected once. An expired-URL failure permits one fresh extraction and one retry for that item; cancellation, network failures and format errors do not trigger refresh. Temporary JSON files are private and removed after use.
- Two media jobs and one independent inspection run concurrently across worker processes through separate shared cache locks. Limits also cover open posts, outstanding items, submission frequency, processing time, tool output, working directories and a 2 GiB storage budget.
- Each item has its own status, progress, failure and cancellation. Retrying a failed/cancelled item creates a distinct attempt so old work cannot overwrite a retry. Batch cancellation preserves completed files. A failed item does not discard other completed outputs.
- ZIP downloads stream completed selected files without additional retained archive files. Failed/cancelled items are excluded; the manifest records exclusions when included in the archive selection. Files are named by item position rather than untrusted post titles.
- Session ownership protects result pages, previews, downloads, archives and cancellations. Media responses support HTTP ranges for video playback and seeking. Preview and save use the same URL with private browser caching and mandatory revalidation. Unchanged content returns 304 without another body transfer, after session ownership and expiry checks; cached bytes may remain on the device.
- Results expire after 24 hours. The scheduler removes expired data every five minutes, cleans incomplete artifacts and detects interrupted jobs. `laravel downloads:prune` runs cleanup manually.

## Responsibilities and dependency injection

Handlers in `handlers/` validate HTTP input, resolve session ownership, delegate and produce responses. Laravel's models and plain action functions handle persistence and state transitions without passing HTTP requests into domain components.

| Component | Responsibility |
| --- | --- |
| `downloads.Service` | Submission and selection orchestration through an injected job dispatcher |
| `actions/` | Admission limits, state transitions, progress, cancellation and expiry |
| `media.Processor` | Format policy and the media pipeline, using injected extractor/converter/workspace contracts |
| `media.YTDLP` | Anonymous inspection, metadata parsing and selected-item downloading |
| `media.FFmpeg` | Container/codec probing, GIF conversion and MP4 remuxing |
| `adapters/processes` | Laravel process execution, timeouts and bounded diagnostics |
| `artifacts.Store` / `artifacts.Reader` | Private workspace and artifact lifecycle, separate from HTTP and tools |
| `artifacts.Local` | Current local-filesystem implementation |
| `downloads.Archiver` / `Archive` | Selection validation and streaming ZIP construction using an artifact reader |
| `jobs/` | Serializable jobs, shared concurrency slots and the Laravel queue dispatcher adapter |
| `responses/` | HTTP file headers, ranges and response lifecycle |
| `services.New` / `bootstrap` | Construction and dependency wiring |

The media pipeline has no Laravel imports. Its extractor, converter and runner can be replaced independently. Storage returns seekable readers rather than exposing filesystem paths to handlers; a storage adapter must also provide a local scratch workspace for tools that require file paths. There is no speculative repository layer around Laravel's ORM.

## Verification

```sh
go test -race ./media ./artifacts ./downloads ./jobs ./responses
STASHMEDIA_TOOL_TESTS=1 go test ./media -run TestPipelineWithAuthorisedSilentFixtureAndRealTools -count=1 -v
go test ./...
go vet ./...
npm run types:check
npm run check
npm run build
```

Core pipeline, storage, queue-option, file-response and ZIP tests run without PostgreSQL. Adapter tests optionally use installed yt-dlp for offline format selection. The opt-in real-tool test generates an original silent clip and exercises extraction, metadata-based downloads, MP4 promotion, GIF conversion and container remuxing; file-URL support is enabled only by that test runner, never in production. Feature tests use Laravel's isolated test database and fake queue/process subsystems. They cover authorisation declarations, inspection, selection, trim validation, session boundaries, partial failures, cancellation/retry races, files, archives, reports, expiry and the public-release gate. They never fetch real X media. After installing the tools, manually verify a public post containing content you own or have permission to download.

The optimisation comparison used the same generated eight-second silent H.264 clip (640 × 360, 759,907 bytes), with a four-second GIF trim. Before and after versions ran sequentially, three times per format, using real yt-dlp/FFmpeg/FFprobe. A test-only runner substituted yt-dlp's local-file Generic extractor for Twitter. The local workflow includes initial extraction, processing and reading the result into a local sink; it excludes database work, queue waiting, user selection time and browser/network delivery.

| Measured median | Before | After |
| --- | ---: | ---: |
| Extraction passes per single-item workflow | 3 | 1 |
| MP4 local workflow | 1,367.60 ms | 795.29 ms |
| GIF local workflow | 1,837.01 ms | 1,330.27 ms |
| GIF conversion alone | 481.57 ms | 485.40 ms |

These are local fixture results, not live X performance. Actual database queue waiting and URL-to-browser end-to-end time were not measured because this execution environment blocks PostgreSQL socket connections. The configured idle polling interval changed from three seconds to one second; that is a configuration change, not a measured queue wait. The response regression test confirms a matching validator returns 304 with no media body, and the database feature tests additionally cover ownership/expiry before conditional responses.

## Privacy, copyright and reports

The footer links to `/legal/privacy`, `/legal/copyright`, `/legal/terms` and `/report`. Reports are private database records retained for 30 days. The operator must review them regularly with:

```sh
laravel misuse:reports
```

Reports do not send email automatically. Set up an operator review process before release. Also configure log retention and ensure the published privacy information accurately describes the deployment. Source URLs or job details can appear in error logs. Never enable request-body or credential logging.

## Public release

Production downloading is disabled by default through `PUBLIC_DOWNLOADS_ENABLED=false`. The local development flow remains available. Do not enable production downloading until the release review is complete; changing the flag is an operator acknowledgement, not evidence of compliance.

Before public operation, review the version of [X's terms](https://x.com/en/tos) applicable to the launch date, the exact anonymous extraction method, and required platform permissions. X restricts automated access; an owner's permission alone does not resolve platform-access restrictions. Obtain legal review and written permissions where required. Recheck terms and tool behavior when they change.

Use HTTPS, `APP_ENV=production`, `APP_DEBUG=false`, secure cookies and a shared database/Redis cache for locks. Run HTTP, workers and scheduler on one host with shared persistent storage for the local adapter. Moving workers across hosts requires shared artifacts and compatible local scratch workspaces. Apply OS/container CPU, memory and disk limits; application quotas are cooperative. Supervise separate workers with `laravel queue:work --queue=inspections --concurrency=1 --sleep=1` and `laravel queue:work --queue=media,default --concurrency=2 --sleep=1`. The `default` queue drains jobs submitted before this change. Queue-start logs report `queue_wait_ms` from enqueue until the job acquires its execution slot, tool logs report stage duration, and completion logs report processing time separately from submission-to-ready time (which includes user selection time). Browser transfer time is separate from all of these. Allow more than eight minutes for graceful shutdown around the four-minute processing timeout.

Accounts, quality controls, other platforms and iPhone share-sheet integration remain outside this iteration.
