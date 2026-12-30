import { defineConfig } from '@playwright/test';

// Dijalankan lewat `pnpm test:e2e` dari root, yang menyiapkan database, API, dan web.
export default defineConfig({
	testDir: 'e2e',
	workers: 1,
	forbidOnly: !!process.env.CI,
	timeout: 30_000,
	reporter: 'list',
	outputDir: 'test-results',
	use: {
		baseURL: process.env.E2E_ORIGIN,
		locale: 'id-ID',
		// Bukan WITA, agar pergeseran timezone perangkat tertangkap.
		timezoneId: 'America/New_York',
		channel: process.env.CI ? undefined : 'chrome',
		screenshot: 'only-on-failure'
	}
});
