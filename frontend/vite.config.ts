import { svelteDevtools } from '@sveltejs/vite-devtools-svelte';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vitest/config';
import { playwright } from '@vitest/browser-playwright';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';

export default defineConfig({
	plugins: [
		svelteDevtools(),
		tailwindcss(),
		sveltekit({
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			// 200.html serves client-side routes like /ui/<folder id> (see internal/server).
			adapter: adapter({ fallback: '200.html' }),
			paths: {
				// The Go server serves the built app under /ui (see internal/server).
				base: '/ui'
			}
		})
	],
	server: {
		// In `vite dev`, forward API requests to a locally running linkz server.
		proxy: {
			'/data': 'http://localhost:8888',
			'/bookmarks': 'http://localhost:8888',
			'/access': 'http://localhost:8888',
			'/login': 'http://localhost:8888',
			'/folders': 'http://localhost:8888',
			'/events': 'http://localhost:8888',
			'/favicon': 'http://localhost:8888'
		}
	},
	test: {
		expect: { requireAssertions: true },
		projects: [
			{
				extends: './vite.config.ts',
				test: {
					name: 'client',
					browser: {
						enabled: true,
						provider: playwright(),
						instances: [{ browser: 'chromium', headless: true }]
					},
					include: ['src/**/*.svelte.{test,spec}.{js,ts}'],
					exclude: ['src/lib/server/**']
				}
			},

			{
				extends: './vite.config.ts',
				test: {
					name: 'server',
					environment: 'node',
					include: ['src/**/*.{test,spec}.{js,ts}'],
					exclude: ['src/**/*.svelte.{test,spec}.{js,ts}']
				}
			}
		]
	},
	devtools: { apply: 'serve', clientAuth: true }
});
