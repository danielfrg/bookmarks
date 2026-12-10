import { writeFileSync } from 'node:fs';
import { fileURLToPath, URL } from 'node:url';
import inertia from '@inertiajs/vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { preferencesScript } from '@ui-sdk/core';
import laravel from 'laravel-vite-plugin';
import { defineConfig, lazyPlugins } from 'vite-plus';
import { colorScheme } from './resources/js/lib/color-scheme';

export default defineConfig({
    lint: {
        ignorePatterns: [
            'public/**',
            'bootstrap/ssr/**',
            'storage/**',
            'target/**',
            'extension/**',
            'resources/js/design-system/**',
            // node:test's `test()` returns a promise nothing awaits.
            'resources/js/**/*.test.ts',
        ],
        options: { denyWarnings: true, typeAware: true, typeCheck: true },
    },
    fmt: {
        printWidth: 120,
        tabWidth: 4,
        singleQuote: true,
        ignorePatterns: ['**/*.md', 'resources/views/**', 'extension/**', 'resources/js/design-system/**'],
    },
    plugins: lazyPlugins(() => [
        laravel({
            input: 'resources/js/app.ts',
            refresh: ['resources/views/**'],
            // The Rust server uses HTTP by default.
            detectTls: false,
        }),
        inertia(),
        svelte(),
        {
            // The root view loads this before anything else, so a saved color scheme never flashes the default.
            name: 'preferences-script',
            buildStart() {
                writeFileSync(
                    fileURLToPath(new URL('./public/preferences.js', import.meta.url)),
                    preferencesScript([colorScheme]),
                );
            },
        },
    ]),
    resolve: { alias: { '@': fileURLToPath(new URL('./resources/js', import.meta.url)) } },
    server: {
        host: 'localhost',
        // The app writes to storage/ and Cargo to target/: neither is a change to the frontend.
        watch: { ignored: ['**/storage/**', '**/target/**'] },
    },
});
