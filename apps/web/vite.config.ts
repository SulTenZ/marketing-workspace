import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vitest/config';
import adapter from '@sveltejs/adapter-vercel';
import { sveltekit } from '@sveltejs/kit/vite';

// Dibaca saat build; hanya diganti untuk Drive tiruan lokal.
const uploadOrigin = (process.env.UPLOAD_ORIGIN ??
	'https://www.googleapis.com') as `https://${string}.${string}`;

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			adapter: adapter(),
			csp: {
				directives: {
					'default-src': ['self'],
					'script-src': ['self'],
					// Toast dan dialog memakai style inline.
					'style-src': ['self', 'unsafe-inline'],
					// Isi file dikirim langsung ke sesi unggah Google Drive.
					'connect-src': ['self', uploadOrigin],
					'img-src': ['self', 'data:'],
					// Pemutar video hasil kerja.
					'frame-src': ['https://drive.google.com'],
					'object-src': ['none'],
					'base-uri': ['none'],
					'form-action': ['self'],
					'frame-ancestors': ['none']
				}
			}
		})
	],
	test: {
		expect: { requireAssertions: true },
		projects: [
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
	}
});
