<script setup lang="ts">
import { onMounted } from 'vue';
import ServerHead from './ServerHead.vue';
import { Link } from '@inertiajs/vue3';
onMounted(() => document.getElementById('public-fallback')?.remove());
</script>
<template>
    <ServerHead />
    <div class="app-shell">
        <header class="site-header">
            <Link href="/" class="brand" aria-label="StashMedia home"
                ><span class="brand-icon" aria-hidden="true">↓</span>StashMedia</Link
            >
            <nav aria-label="Main navigation">
                <Link href="/">Downloader</Link><Link href="/twitter-video-downloader">Videos</Link
                ><Link href="/twitter-gif-downloader">GIFs</Link><Link href="/report">Report misuse</Link>
            </nav>
        </header>
        <main class="main-content"><slot /></main>
        <footer class="site-footer">
            <span>StashMedia · Not affiliated with X.</span>
            <nav aria-label="Legal information">
                <Link href="/legal/privacy">Privacy</Link><Link href="/legal/copyright">Copyright</Link
                ><Link href="/legal/terms">Terms</Link><Link href="/report">Report misuse</Link>
            </nav>
        </footer>
    </div>
</template>
