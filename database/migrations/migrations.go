package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_sessions_table", Run: createSessionsTable},
	{Name: "0001_01_01_000002_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000003_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_26_000000_create_downloads_table", Run: createDownloadsTable},
	{Name: "2026_12_27_000000_create_media_items_table", Run: createMediaItemsTable},
	{Name: "2026_12_27_000001_add_authorization_to_downloads", Run: addAuthorizationToDownloads},
	{Name: "2026_12_27_000002_create_misuse_reports_table", Run: createMisuseReportsTable},
	{Name: "2026_12_27_000003_add_media_metadata", Run: addMediaMetadata},
	{Name: "2026_12_27_000004_add_media_quality", Run: addMediaQuality},
}
