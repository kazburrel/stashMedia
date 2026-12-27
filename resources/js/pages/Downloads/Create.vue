<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { Link, router, useForm, usePoll, usePage } from '@inertiajs/vue3';
import AppLayout from '../../components/AppLayout.vue';
import DownloadGuide from '../../components/DownloadGuide.vue';
import RecaptchaNotice from '../../components/RecaptchaNotice.vue';
import { useRecaptcha } from '../../composables/useRecaptcha';

type Download = {
    id: string;
    url: string;
    status: string;
    failure: string;
    expires_at: string;
    mp4_bytes: number;
    gif_bytes: number;
};
type Quality = {
    value: string;
    label: string;
    width: number;
    height: number;
    estimated_bytes: number;
    transcode: boolean;
    supported: boolean;
};
type Item = {
    qualities: Quality[];
    quality: string;
    gif_preset: string;
    width: number;
    height: number;
    id: string;
    position: number;
    title: string;
    thumbnail: string;
    kind: string;
    duration_ms: number;
    selected: boolean;
    format: 'mp4' | 'gif';
    start_ms: number;
    end_ms: number;
    status: string;
    progress: number;
    failure: string;
    bytes: number;
};
type Choice = {
    id: string;
    format: 'mp4' | 'gif';
    start_ms: number;
    end_ms: number;
    quality: string;
    gif_preset: string;
};
type Draft = {
    checked: boolean;
    format: 'mp4' | 'gif';
    start: string | number;
    end: string | number;
    quality: string;
    gif_preset: string;
};
const props = defineProps<{
    download: Download | null;
    items: Item[];
    missingTools: string[];
    downloadsEnabled: boolean;
}>();
const page = usePage();
const publicPage = computed(
    () =>
        page.props.publicPage as
            | {
                  path: string;
                  heading: string;
                  intro: string;
                  sections: { title: string; text: string }[];
                  faqs: { title: string; text: string }[];
              }
            | undefined,
);
const protection = useRecaptcha();
const bulkQuality = ref('original');
const form = useForm({ url: props.download?.url ?? '', authorized: false, recaptcha_token: '' });
watch(
    () => form.url,
    () => {
        form.authorized = false;
    },
);
const selection = useForm<{ items: Choice[]; recaptcha_token: string }>({ items: [], recaptcha_token: '' });
const drafts = reactive<Record<string, Draft>>({});
const notice = ref('');
const cancelling = ref('');
const failedImages = reactive<Record<string, boolean>>({});
const failedPreviews = reactive<Record<string, boolean>>({});
const pending = (item: Item) => ['queued', 'downloading', 'converting'].includes(item.status);
const configurable = (item: Item) =>
    ['available', 'failed', 'cancelled'].includes(item.status) && item.duration_ms <= 600000;
const inspection = computed(() => !!props.download && ['queued', 'inspecting'].includes(props.download.status));
const availabilityMessage = computed(() => {
    if (props.missingTools.length)
        return `Downloads are disabled until these server tools are installed: ${props.missingTools.join(', ')}.`;
    if (!props.downloadsEnabled) return 'Downloads are temporarily unavailable.';
    return '';
});
const activeItems = computed(() => props.items.filter(pending));
const readyItems = computed(() => props.items.filter((item) => item.status === 'ready'));
const failedItems = computed(() => props.items.filter((item) => item.status === 'failed'));
const choices = computed(() => props.items.filter((item) => configurable(item) && drafts[item.id]?.checked));
const archiveItems = computed(() => readyItems.value.filter((item) => drafts[item.id]?.checked));
const { start, stop } = usePoll(1500, { only: ['download', 'items'] }, { autoStart: false });
watch(
    () => inspection.value || activeItems.value.length > 0,
    (active) => (active ? start() : stop()),
    { immediate: true },
);
watch(
    () => props.items,
    (items) => {
        for (const item of items) {
            if (!drafts[item.id])
                drafts[item.id] = {
                    checked: true,
                    quality:
                        item.qualities?.find((quality) => quality.supported && quality.value === item.quality)?.value ??
                        item.qualities?.find((quality) => quality.supported)?.value ??
                        'original',
                    gif_preset: item.gif_preset || 'balanced',
                    format: item.format,
                    start: item.start_ms / 1000,
                    end: item.end_ms > 0 ? item.end_ms / 1000 : Math.min(item.duration_ms || 30000, 30000) / 1000,
                };
        }
    },
    { immediate: true },
);
const zipURL = computed(() => {
    const params = new URLSearchParams();
    archiveItems.value.forEach((item) => params.append('items[]', item.id));
    return `/downloads/${props.download?.id}/archive?${params.toString()}`;
});
const expiry = computed(() => (props.download ? new Date(props.download.expires_at).toLocaleString() : ''));
function duration(ms: number) {
    if (!ms) return 'Duration unavailable';
    const seconds = Math.ceil(ms / 1000);
    return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;
}
function bytes(size: number) {
    return `${(size / 1024 / 1024).toFixed(1)} MiB`;
}
function file(item: Item) {
    return `/media/${item.id}/file`;
}
function toggleAll(checked: boolean) {
    props.items
        .filter((item) => !pending(item) && item.duration_ms <= 600000)
        .forEach((item) => {
            drafts[item.id].checked = checked;
        });
}
async function paste() {
    try {
        form.url = await navigator.clipboard.readText();
        notice.value = '';
    } catch {
        notice.value = 'Paste the link into the URL field using your keyboard or touch menu.';
    }
}
async function inspect() {
    if (form.processing || protection.verifying.value) return;
    notice.value = '';
    try {
        form.recaptcha_token = await protection.token('inspect');
        form.post('/downloads', {
            preserveScroll: true,
            onFinish: () => {
                form.recaptcha_token = '';
            },
        });
    } catch (error) {
        form.setError(
            'recaptcha_token',
            error instanceof Error ? error.message : 'Verification failed. Please try again.',
        );
    }
}
function clipError(item: Item) {
    const draft = drafts[item.id];
    if (draft.format !== 'gif')
        return item.qualities?.some((quality) => quality.value === draft.quality && quality.supported)
            ? ''
            : 'Choose an available video quality.';
    const start = Number(draft.start);
    const end = Number(draft.end);
    if (
        String(draft.start).trim() === '' ||
        String(draft.end).trim() === '' ||
        !Number.isFinite(start) ||
        !Number.isFinite(end) ||
        start < 0 ||
        end <= start
    )
        return 'Enter a valid start and end time.';
    if (end - start > 30) return 'GIF clips can be up to 30 seconds.';
    if (end * 1000 > (item.duration_ms || 600000)) return 'The end time exceeds the source duration.';
    return '';
}
async function processItems(single?: Item) {
    const items = single ? [single] : choices.value;
    if (!props.download || items.length === 0 || selection.processing || protection.verifying.value) return;
    const invalid = items.find((item) => clipError(item));
    if (invalid) {
        selection.setError('items', `Media ${invalid.position}: ${clipError(invalid)}`);
        return;
    }
    selection.clearErrors();
    selection.items = items.map((item) => ({
        id: item.id,
        quality: drafts[item.id].quality,
        gif_preset: drafts[item.id].gif_preset,
        format: drafts[item.id].format,
        start_ms: drafts[item.id].format === 'gif' ? Math.round(Number(drafts[item.id].start) * 1000) : 0,
        end_ms: drafts[item.id].format === 'gif' ? Math.round(Number(drafts[item.id].end) * 1000) : 0,
    }));
    try {
        selection.recaptcha_token = await protection.token('process');
        selection.post(`/downloads/${props.download.id}/selections`, {
            preserveScroll: true,
            onFinish: () => {
                selection.recaptcha_token = '';
            },
        });
    } catch (error) {
        selection.setError(
            'recaptcha_token',
            error instanceof Error ? error.message : 'Verification failed. Please try again.',
        );
    }
}
function cancel(item?: Item) {
    if (!props.download || cancelling.value) return;
    cancelling.value = item?.id ?? 'all';
    router.delete(item ? `/media/${item.id}` : `/downloads/${props.download.id}`, {
        preserveScroll: true,
        onFinish: () => {
            cancelling.value = '';
        },
        onError: () => {
            notice.value = 'Cancellation failed. Please try again.';
        },
    });
}
const bulkOptions = computed(() => {
    const videos = choices.value.filter((item) => drafts[item.id].format === 'mp4');
    if (!videos.length) return [];
    return (videos[0].qualities ?? []).filter(
        (quality) =>
            quality.supported &&
            videos.every((item) =>
                item.qualities?.some((option) => option.value === quality.value && option.supported),
            ),
    );
});
watch(
    bulkOptions,
    (options) => {
        if (!options.some((option) => option.value === bulkQuality.value))
            bulkQuality.value = options[0]?.value ?? 'original';
    },
    { immediate: true },
);
function applyQuality() {
    if (!bulkOptions.value.some((option) => option.value === bulkQuality.value)) return;
    choices.value
        .filter((item) => drafts[item.id].format === 'mp4')
        .forEach((item) => {
            drafts[item.id].quality = bulkQuality.value;
        });
}
function qualityLabel(quality: Quality) {
    const resolution = quality.width && quality.height ? ` · ${quality.width}×${quality.height}` : '';
    const estimate = quality.estimated_bytes > 0 ? ` · estimated ${bytes(quality.estimated_bytes)}` : '';
    return quality.label + resolution + estimate + (quality.transcode ? ' · compression required' : '');
}
function label(item: Item) {
    return (
        (
            {
                available: 'Not processed',
                queued: 'Queued',
                downloading: 'Downloading',
                converting: 'Converting',
                ready: 'Ready',
                failed: 'Failed',
                cancelled: 'Cancelled',
            } as Record<string, string>
        )[item.status] ?? item.status
    );
}
</script>

<template>
    <AppLayout>
        <section class="intro">
            <h1>{{ !download && publicPage?.path ? publicPage.heading : 'Your media download' }}</h1>
            <p>
                {{
                    !download && publicPage?.path
                        ? publicPage.intro
                        : 'Select media, choose an output and save completed files.'
                }}
            </p>
        </section>
        <section class="download-box" aria-label="Post URL">
            <form @submit.prevent="inspect">
                <label for="post-url" class="input-label">X / Twitter post URL</label>
                <div class="link-entry">
                    <div class="link-field">
                        <input
                            id="post-url"
                            v-model="form.url"
                            type="url"
                            inputmode="url"
                            required
                            autocomplete="off"
                            autocapitalize="off"
                            spellcheck="false"
                            placeholder="https://x.com/username/status/123456789"
                            :aria-invalid="!!form.errors.url"
                            :disabled="form.processing || inspection"
                        /><button
                            type="button"
                            class="paste-button"
                            :disabled="form.processing || inspection"
                            @click="paste"
                        >
                            Paste
                        </button>
                    </div>
                    <button
                        type="submit"
                        class="button primary"
                        :disabled="
                            form.processing ||
                            protection.verifying.value ||
                            inspection ||
                            !downloadsEnabled ||
                            missingTools.length > 0
                        "
                        :aria-describedby="availabilityMessage ? 'download-availability' : undefined"
                        :title="availabilityMessage || undefined"
                    >
                        {{
                            form.processing || protection.verifying.value || inspection
                                ? 'Finding media…'
                                : missingTools.length
                                  ? 'Setup required'
                                  : !downloadsEnabled
                                    ? 'Unavailable'
                                    : 'Find media'
                        }}
                    </button>
                </div>
                <p v-if="availabilityMessage" id="download-availability" class="alert warning" role="status">
                    {{ availabilityMessage }}
                </p>
                <p v-if="form.errors.url" class="form-error" role="alert">{{ form.errors.url }}</p>
                <label class="permission"
                    ><input
                        v-model="form.authorized"
                        type="checkbox"
                        required
                        :disabled="form.processing || inspection"
                    /><span>I own this media or have permission to download it.</span></label
                >
                <p v-if="form.errors.authorized" class="form-error" role="alert">{{ form.errors.authorized }}</p>
                <p v-if="form.errors.recaptcha_token" class="form-error" role="alert">
                    {{ form.errors.recaptcha_token }}
                </p>
                <RecaptchaNotice />
            </form>
            <p class="limits">
                Public posts only · Up to 8 items · Sources up to 10 minutes / 100 MiB · GIF clips up to 30 seconds
            </p>
        </section>
        <p v-if="notice" class="alert" role="status">{{ notice }}</p>
        <section v-if="inspection" class="inspection-status" aria-live="polite">
            <span class="spinner" aria-hidden="true"></span>
            <div>
                <strong>{{
                    download?.status === 'queued' ? 'Waiting for a processing slot' : 'Inspecting post'
                }}</strong>
                <p>Checking available videos and GIFs.</p>
            </div>
            <button type="button" class="button small" :disabled="!!cancelling" @click="cancel()">Cancel</button>
        </section>
        <section v-else-if="download && items.length === 0" class="empty-result" role="status">
            <template v-if="download.status === 'ready' && (download.mp4_bytes || download.gif_bytes)"
                ><h2>Previous download</h2>
                <div class="button-row">
                    <a class="button primary" :href="`/downloads/${download.id}/files/mp4?save=true`">Download MP4</a
                    ><a class="button" :href="`/downloads/${download.id}/files/gif?save=true`">Download GIF</a>
                </div></template
            >
            <template v-else
                ><h2>{{ download.status === 'cancelled' ? 'Cancelled' : 'No media available' }}</h2>
                <p>{{ download.failure || 'Submit another public post to try again.' }}</p></template
            >
            <Link href="/" class="text-link">Start again</Link>
        </section>
        <section v-if="items.length" class="results" aria-label="Media results">
            <div class="results-heading">
                <div>
                    <h2>{{ items.length }} media {{ items.length === 1 ? 'item' : 'items' }} found</h2>
                    <p class="muted">
                        {{ readyItems.length }} ready<span v-if="activeItems.length">
                            · {{ activeItems.length }} processing</span
                        ><span v-if="failedItems.length"> · {{ failedItems.length }} failed</span>
                    </p>
                </div>
                <div class="button-row">
                    <button class="button small" type="button" @click="toggleAll(true)">Select all</button
                    ><button class="button small" type="button" @click="toggleAll(false)">Clear</button
                    ><button
                        v-if="activeItems.length || download?.status === 'selecting'"
                        class="button small danger"
                        type="button"
                        :disabled="!!cancelling"
                        @click="cancel()"
                    >
                        Cancel all
                    </button>
                </div>
            </div>
            <p v-if="selection.errors.recaptcha_token" class="alert error" role="alert">
                {{ selection.errors.recaptcha_token }}
            </p>
            <div v-if="bulkOptions.length" class="bulk-quality">
                <label for="bulk-quality">Video quality for checked items</label
                ><select id="bulk-quality" v-model="bulkQuality">
                    <option v-for="option in bulkOptions" :key="option.value" :value="option.value">
                        {{ option.label }}
                    </option></select
                ><button
                    type="button"
                    class="button small"
                    :disabled="selection.processing || protection.verifying.value"
                    @click="applyQuality"
                >
                    Apply to selected videos
                </button>
            </div>
            <p v-if="selection.errors.items" class="alert error" role="alert">{{ selection.errors.items }}</p>
            <div class="media-grid">
                <article
                    v-for="item in items"
                    :key="item.id"
                    class="media-card"
                    :class="{ checked: drafts[item.id]?.checked }"
                >
                    <div class="media-card-header">
                        <label
                            ><input
                                v-model="drafts[item.id].checked"
                                type="checkbox"
                                :disabled="
                                    selection.processing ||
                                    protection.verifying.value ||
                                    pending(item) ||
                                    item.duration_ms > 600000
                                "
                                :aria-label="`Select media ${item.position}`"
                            /><strong>Media {{ item.position }}</strong></label
                        ><span class="type-tag"
                            >{{ item.kind === 'gif' ? 'GIF' : 'Video' }} · {{ duration(item.duration_ms) }}</span
                        >
                    </div>
                    <div class="media-preview">
                        <video
                            v-if="item.status === 'ready' && item.format === 'mp4' && !failedPreviews[item.id]"
                            :src="file(item)"
                            :poster="item.thumbnail || undefined"
                            controls
                            playsinline
                            preload="metadata"
                            @error="failedPreviews[item.id] = true"
                        ></video>
                        <img
                            v-else-if="item.status === 'ready' && item.format === 'gif' && !failedPreviews[item.id]"
                            :src="file(item)"
                            :alt="`GIF preview for media ${item.position}`"
                            loading="lazy"
                            decoding="async"
                            @error="failedPreviews[item.id] = true"
                        />
                        <img
                            v-else-if="item.thumbnail && !failedImages[item.id]"
                            :src="item.thumbnail"
                            :alt="`Thumbnail for media ${item.position}`"
                            referrerpolicy="no-referrer"
                            loading="lazy"
                            @error="failedImages[item.id] = true"
                        />
                        <div v-else class="preview-placeholder">
                            <span aria-hidden="true">▶</span><span>Preview unavailable</span>
                        </div>
                    </div>
                    <div class="media-card-body">
                        <p v-if="item.title" class="media-title" :title="item.title">{{ item.title }}</p>
                        <div class="status-row">
                            <span class="status-badge" :class="item.status">{{ label(item) }}</span
                            ><span v-if="item.status === 'ready'" class="muted"
                                >{{ item.format.toUpperCase() }} ·
                                {{ item.width && item.height ? `${item.width}×${item.height} · ` : ''
                                }}{{ bytes(item.bytes) }}</span
                            ><span v-if="pending(item)" class="muted">{{
                                item.status === 'queued' ? 'Waiting' : `${item.progress}%`
                            }}</span>
                        </div>
                        <div
                            v-if="pending(item)"
                            class="progress-track"
                            role="progressbar"
                            :aria-label="`Media ${item.position} progress`"
                            :aria-valuenow="item.status === 'queued' ? undefined : item.progress"
                            :aria-valuemin="0"
                            :aria-valuemax="100"
                        >
                            <span
                                :class="{ indeterminate: item.status === 'queued' }"
                                :style="{ width: `${item.progress}%` }"
                            ></span>
                        </div>
                        <p v-if="item.failure" class="form-error" role="status">{{ item.failure }}</p>
                        <p v-if="item.duration_ms > 600000" class="form-error">
                            This source exceeds the 10-minute limit.
                        </p>
                        <p v-if="failedPreviews[item.id]" class="form-error">
                            The preview could not load. The file may have expired.
                        </p>
                        <template v-if="configurable(item)">
                            <label :for="`format-${item.id}`" class="format-label"
                                >Output format<select
                                    :id="`format-${item.id}`"
                                    v-model="drafts[item.id].format"
                                    :disabled="selection.processing || protection.verifying.value"
                                >
                                    <option value="mp4">MP4 video</option>
                                    <option value="gif">Animated GIF</option>
                                </select></label
                            >
                            <label
                                v-if="drafts[item.id].format === 'mp4'"
                                :for="`quality-${item.id}`"
                                class="format-label"
                                >Video quality<select
                                    :id="`quality-${item.id}`"
                                    v-model="drafts[item.id].quality"
                                    :disabled="selection.processing || protection.verifying.value"
                                >
                                    <option
                                        v-for="option in item.qualities"
                                        :key="option.value"
                                        :value="option.value"
                                        :disabled="!option.supported"
                                    >
                                        {{ qualityLabel(option) }}
                                    </option>
                                </select></label
                            >
                            <label v-else :for="`preset-${item.id}`" class="format-label"
                                >GIF preset<select
                                    :id="`preset-${item.id}`"
                                    v-model="drafts[item.id].gif_preset"
                                    :disabled="selection.processing || protection.verifying.value"
                                >
                                    <option value="small">Small · up to 320×480, 8 fps, 64 colours</option>
                                    <option value="balanced">Balanced · up to 480×720, 12 fps, 128 colours</option>
                                    <option value="high">High · up to 640×960, 15 fps, 192 colours</option>
                                </select></label
                            >
                            <div v-if="drafts[item.id].format === 'gif'" class="trim-controls">
                                <div class="trim-fields">
                                    <label :for="`start-${item.id}`"
                                        >Start (seconds)<input
                                            :id="`start-${item.id}`"
                                            v-model="drafts[item.id].start"
                                            :disabled="selection.processing || protection.verifying.value"
                                            type="number"
                                            min="0"
                                            :max="(item.duration_ms || 600000) / 1000"
                                            step="0.1"
                                            inputmode="decimal" /></label
                                    ><label :for="`end-${item.id}`"
                                        >End (seconds)<input
                                            :id="`end-${item.id}`"
                                            v-model="drafts[item.id].end"
                                            :disabled="selection.processing || protection.verifying.value"
                                            type="number"
                                            min="0.1"
                                            :max="(item.duration_ms || 600000) / 1000"
                                            step="0.1"
                                            inputmode="decimal"
                                    /></label>
                                </div>
                                <p class="field-help">
                                    Maximum 30 seconds. No audio. If the source duration is unknown, the end is capped
                                    at the source end.
                                </p>
                                <p v-if="clipError(item)" class="form-error">{{ clipError(item) }}</p>
                            </div>
                            <button
                                v-if="item.status === 'failed' || item.status === 'cancelled'"
                                type="button"
                                class="button retry"
                                :disabled="
                                    selection.processing ||
                                    protection.verifying.value ||
                                    !downloadsEnabled ||
                                    !!clipError(item)
                                "
                                @click="processItems(item)"
                            >
                                Retry item
                            </button>
                        </template>
                        <a
                            v-if="item.status === 'ready'"
                            class="button primary full"
                            :href="file(item)"
                            :download="`stashmedia-${item.id}.${item.format}`"
                            >Download {{ item.format.toUpperCase() }} <span aria-hidden="true">↓</span></a
                        >
                        <button
                            v-if="pending(item)"
                            type="button"
                            class="button full"
                            :disabled="!!cancelling"
                            @click="cancel(item)"
                        >
                            {{ cancelling === item.id ? 'Cancelling…' : 'Cancel item' }}
                        </button>
                    </div>
                </article>
            </div>
            <div class="selection-bar">
                <div>
                    <strong>{{ choices.length }} {{ choices.length === 1 ? 'item' : 'items' }} to process</strong>
                    <p class="muted">
                        Two downloads can run at a time; heavy conversions run one at a time. Completed files remain
                        available if another item fails.
                    </p>
                </div>
                <div class="button-row">
                    <button
                        v-if="choices.length"
                        type="button"
                        class="button primary"
                        :disabled="selection.processing || protection.verifying.value || !downloadsEnabled"
                        @click="processItems()"
                    >
                        {{
                            selection.processing || protection.verifying.value
                                ? 'Submitting…'
                                : `Process selected (${choices.length})`
                        }}</button
                    ><a
                        v-if="archiveItems.length"
                        class="button"
                        :class="{ disabled: activeItems.length > 0 }"
                        :aria-disabled="activeItems.length > 0"
                        :href="activeItems.length ? undefined : zipURL"
                        download
                        >Download ZIP ({{ archiveItems.length }})</a
                    >
                </div>
            </div>
            <p class="result-info">
                ZIP includes checked, completed files. Failed and cancelled items are excluded. Files expire
                {{ expiry }}.
            </p>
            <Link href="/" class="text-link">Submit another post</Link>
        </section>
        <DownloadGuide v-if="!download && publicPage?.path" :page="publicPage" />
    </AppLayout>
</template>
