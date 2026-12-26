<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';
import AppLayout from '../components/AppLayout.vue';
defineProps<{ error: { status: number; message: string } }>();
</script>
<template>
    <Head :title="String(error.status)" /><AppLayout
        ><section class="error-page">
            <p class="error-code">{{ error.status }}</p>
            <h1>{{ error.status === 404 ? 'Page or file not found' : 'Request could not be completed' }}</h1>
            <p>{{ error.message }}</p>
            <Link class="button primary" href="/">Back to downloader</Link>
        </section></AppLayout
    >
</template>
