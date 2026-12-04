<script setup lang="ts">
defineProps<{ body: string; rich: boolean }>();
</script>
<template>
    <div
        v-if="rich"
        class="min-w-0 overflow-x-auto break-words leading-relaxed [&_a]:text-brand-800 [&_a]:underline [&_blockquote]:border-l-4 [&_blockquote]:border-sabbia-500 [&_blockquote]:pl-4 [&_caption]:pb-2 [&_h2]:mt-5 [&_h2]:text-xl [&_h2]:font-semibold [&_h3]:mt-4 [&_h3]:font-semibold [&_img]:my-4 [&_img]:h-auto [&_img]:max-w-full [&_li]:ml-6 [&_ol]:my-3 [&_ol]:list-decimal [&_p]:my-3 [&_pre]:overflow-x-auto [&_table]:my-4 [&_table]:border-collapse [&_td]:border [&_td]:border-zinc-300 [&_td]:p-2 [&_th]:border [&_th]:border-zinc-300 [&_th]:bg-sabbia-100 [&_th]:p-2 [&_ul]:my-3 [&_ul]:list-disc"
        v-html="body"
    />
    <p v-else class="whitespace-pre-line break-words leading-relaxed">{{ body }}</p>
</template>
