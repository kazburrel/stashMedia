<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import AppLayout from '../../components/AppLayout.vue';
defineProps<{ section: 'privacy' | 'copyright' | 'terms' }>();
const titles = { privacy: 'Privacy', copyright: 'Copyright & authorised use', terms: 'Terms of use' };
</script>
<template>
    <AppLayout
        ><article class="legal-page">
            <h1>{{ titles[section] }}</h1>
            <p class="muted">Last updated: 26 December 2026</p>
            <template v-if="section === 'privacy'">
                <h2>Data we process</h2>
                <p>
                    Submitted post URLs, discovered media metadata, selected output formats and trim times are stored
                    with a browser-session identifier. Session and request processing may use IP addresses and browser
                    information for operation and rate limiting. No X login, password or session cookie is requested.
                </p>
                <h2>Storage and deletion</h2>
                <p>
                    Media files and request metadata expire 24 hours after submission. Cleanup runs every five minutes
                    while the scheduler is running. Failed and cancelled work is removed after processing stops;
                    interrupted work is removed by scheduled cleanup. Archives are streamed on demand and are not stored
                    as separate files. Your browser may cache completed files to reuse them for preview and saving.
                    Access is revalidated with the server before reuse; files you save to your device remain until you
                    delete them.
                </p>
                <h2>Access and external services</h2>
                <p>
                    Only the originating browser session can access its job pages, previews and downloads. Sharing a
                    result-page URL does not grant access. Thumbnail images may load directly from X's media CDN, which
                    receives the network request. The server contacts X to inspect and fetch selected media.
                </p>
                <h2>Spam protection</h2>
                <p>
                    When enabled by the operator, Google reCAPTCHA v3 checks inspection, processing and report
                    submissions. Google may process browser and device information and set cookies for risk analysis.
                    Verification tokens are sent to Google and are not logged. When disabled, StashMedia does not load
                    the reCAPTCHA script or make verification requests. Google’s
                    <a href="https://policies.google.com/privacy" rel="noopener noreferrer" target="_blank"
                        >Privacy Policy</a
                    >
                    and
                    <a href="https://policies.google.com/terms" rel="noopener noreferrer" target="_blank"
                        >Terms of Service</a
                    >
                    apply when reCAPTCHA is used.
                </p>
                <h2>Reports and logs</h2>
                <p>
                    Misuse reports contain the post URL, optional request ID, your email address and explanation.
                    Reports are private to the operator and deleted after 30 days. Server logs may contain request
                    identifiers, post URLs and error details. Log retention is controlled by the hosting operator;
                    before public deployment it must be configured and disclosed. Do not include passwords, tokens or
                    unnecessary personal information in a report.
                </p>
            </template>
            <template v-else-if="section === 'copyright'">
                <h2>Download only with authorisation</h2>
                <p>
                    Use StashMedia only for content you own or have permission or another valid legal basis to download.
                    Public availability is not proof of permission. Submitting a request confirms your declaration;
                    StashMedia does not independently verify ownership.
                </p>
                <p>
                    Copyright and other rights remain with their respective owners. Downloading or converting media does
                    not grant rights to redistribute it. Do not use the service for infringing, unlawful or
                    privacy-invasive purposes.
                </p>
                <h2>Report misuse</h2>
                <p>
                    If you believe a request or file violates your rights,
                    <Link href="/report">submit a misuse report</Link> with the post URL, request ID if known, your
                    contact email and an explanation. Avoid including sensitive information. Reports are available
                    privately to the operator for review.
                </p>
            </template>
            <template v-else>
                <h2>Supported use</h2>
                <p>
                    StashMedia supports anonymously accessible public X posts. Do not submit private posts, credentials
                    or cookies. The application does not offer login, credential import or access-control bypass
                    features. Availability depends on the source platform and extraction tools.
                </p>
                <h2>Limits</h2>
                <p>
                    Up to eight media items per post, sources up to ten minutes and 100 MiB, and GIF clips up to 30
                    seconds. Processing, storage and request limits apply. Temporary results expire after 24 hours.
                </p>
                <h2>Platform terms and public release</h2>
                <p>
                    Authorisation from a content owner and permission to access a platform are separate requirements.
                    X's applicable terms and any required platform permissions must be reviewed before public operation.
                    Public downloads are disabled in production by default until the operator completes that review.
                    This notice is not a declaration that automated extraction is compliant.
                </p>
                <p>
                    StashMedia is independent and is not affiliated with or endorsed by X. Read
                    <a href="https://x.com/en/tos" target="_blank" rel="noopener noreferrer">X's current terms</a> and
                    our <Link href="/legal/privacy">privacy information</Link>.
                </p>
            </template>
            <Link href="/" class="button">Back to downloader</Link>
        </article></AppLayout
    >
</template>
