<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
defineProps<{ page: { sections: { title: string; text: string }[]; faqs: { title: string; text: string }[] } }>();
</script>
<template>
    <section class="usage-notes" aria-label="Download guide">
        <template v-for="section in page.sections" :key="section.title"
            ><h2>{{ section.title }}</h2>
            <p>{{ section.text }}</p></template
        >
    </section>
    <section class="usage-notes" aria-label="Frequently asked questions">
        <h2>Frequently asked questions</h2>
        <details v-for="question in page.faqs" :key="question.title">
            <summary>{{ question.title }}</summary>
            <p>{{ question.text }}</p>
        </details>
    </section>
    <nav class="guide-links" aria-label="Downloader guides">
        <Link href="/">All X media</Link><Link href="/twitter-video-downloader">Video download guide</Link
        ><Link href="/twitter-gif-downloader">GIF download guide</Link>
    </nav>
</template>
