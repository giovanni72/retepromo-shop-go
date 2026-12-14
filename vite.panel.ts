import { defineConfig } from 'vite-plus';
import vue from '@vitejs/plugin-vue';
import tailwindcss from '@tailwindcss/vite';
export default defineConfig({
    publicDir: false,
    plugins: [vue(), tailwindcss()],
    define: { 'process.env.NODE_ENV': JSON.stringify('production') },
    build: {
        outDir: 'storage/platform',
        emptyOutDir: true,
        lib: {
            entry: 'resources/js/platform/main.ts',
            formats: ['es'],
            fileName: () => 'panel.js',
            cssFileName: 'panel',
        },
    },
});
