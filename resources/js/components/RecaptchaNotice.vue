<script setup lang="ts">
import { computed } from 'vue';
import { usePage } from '@inertiajs/vue3';
const page = usePage();
const enabled = computed(() => (page.props.recaptcha as { enabled?: boolean } | undefined)?.enabled === true);
</script>
<template>
    <p v-if="enabled" class="field-help recaptcha-notice">
        Protected by reCAPTCHA. Google’s
        <a href="https://policies.google.com/privacy" target="_blank" rel="noopener noreferrer">Privacy Policy</a> and
        <a href="https://policies.google.com/terms" target="_blank" rel="noopener noreferrer">Terms of Service</a>
        apply.
    </p>
</template>
