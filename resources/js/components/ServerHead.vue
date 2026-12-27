<script setup lang="ts">
import { computed } from 'vue';
import { Head, usePage } from '@inertiajs/vue3';

const page = usePage();
// The installed Vue adapter predates serverHead; keep its existing head manager in control.
const tags = computed(() => {
    const values = page.props.head;
    if (!Array.isArray(values)) return [];
    const document = new DOMParser().parseFromString(
        values.filter((value): value is string => typeof value === 'string').join(''),
        'text/html',
    );
    return Array.from(document.head.children)
        .filter((element) => ['TITLE', 'META', 'LINK'].includes(element.tagName))
        .map((element) => {
            const attributes = Object.fromEntries(
                Array.from(element.attributes).map((attribute) => [attribute.name, attribute.value]),
            );
            const key = attributes['data-inertia'];
            delete attributes['data-inertia'];
            attributes['head-key'] = key;
            return {
                tag: element.tagName.toLowerCase(),
                attributes,
                key,
                text: element.tagName === 'TITLE' ? element.innerHTML : '',
            };
        });
});
</script>
<template>
    <Head
        ><component :is="tag.tag" v-for="tag in tags" :key="tag.key" v-bind="tag.attributes">{{
            tag.text
        }}</component></Head
    >
</template>
