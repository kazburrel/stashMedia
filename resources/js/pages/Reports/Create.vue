<script setup lang="ts">
import { Link, useForm } from '@inertiajs/vue3';
import AppLayout from '../../components/AppLayout.vue';
import RecaptchaNotice from '../../components/RecaptchaNotice.vue';
import { useRecaptcha } from '../../composables/useRecaptcha';
const protection = useRecaptcha();
defineProps<{ sent: boolean }>();
const form = useForm({ url: '', request_id: '', email: '', reason: '', recaptcha_token: '' });
async function submit() {
    if (form.processing || protection.verifying.value) return;
    try {
        form.recaptcha_token = await protection.token('report');
        form.post('/report', {
            preserveScroll: true,
            onSuccess: () => form.reset(),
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
</script>
<template>
    <AppLayout
        ><section class="report-page">
            <h1>Report misuse</h1>
            <p>
                Report a copyright, privacy or other misuse concern. Do not include passwords, cookies or access tokens.
            </p>
            <p v-if="sent" class="alert success" role="status">
                Your report was received and is available to the operator for review.
            </p>
            <form v-else class="report-form" @submit.prevent="submit">
                <label for="report-url"
                    >X post URL<input
                        id="report-url"
                        v-model="form.url"
                        type="url"
                        required
                        maxlength="2048"
                        placeholder="https://x.com/username/status/…"
                /></label>
                <p v-if="form.errors.url" class="form-error" role="alert">{{ form.errors.url }}</p>
                <label for="report-request"
                    >Request ID (optional)<input
                        id="report-request"
                        v-model="form.request_id"
                        maxlength="36"
                        autocomplete="off"
                /></label>
                <p v-if="form.errors.request_id" class="form-error">{{ form.errors.request_id }}</p>
                <label for="report-email"
                    >Contact email<input
                        id="report-email"
                        v-model="form.email"
                        type="email"
                        required
                        maxlength="254"
                        autocomplete="email"
                /></label>
                <p v-if="form.errors.email" class="form-error" role="alert">{{ form.errors.email }}</p>
                <label for="report-reason"
                    >What happened?<textarea
                        id="report-reason"
                        v-model="form.reason"
                        required
                        minlength="20"
                        maxlength="3000"
                        rows="5"
                    ></textarea>
                </label>
                <p v-if="form.errors.reason" class="form-error" role="alert">{{ form.errors.reason }}</p>
                <p class="field-help">
                    Reports are private and retained for up to 30 days.
                    <Link href="/legal/privacy">Privacy information</Link>
                </p>
                <p v-if="form.errors.recaptcha_token" class="form-error" role="alert">
                    {{ form.errors.recaptcha_token }}
                </p>
                <RecaptchaNotice />
                <button type="submit" class="button primary" :disabled="form.processing || protection.verifying.value">
                    {{ form.processing || protection.verifying.value ? 'Submitting…' : 'Submit report' }}
                </button>
            </form>
            <Link href="/" class="text-link">Back to downloader</Link>
        </section></AppLayout
    >
</template>
