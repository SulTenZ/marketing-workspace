import { fileURLToPath } from 'node:url';
import { expect, type Browser, type BrowserContext, type Page } from '@playwright/test';

const password = process.env.E2E_PASSWORD!;

export async function signIn(page: Page, username: string, secret = password) {
	await page.getByLabel('Username atau email').fill(username);
	await page.getByLabel('Password').fill(secret);
	await page.getByRole('button', { name: 'Masuk' }).click();
}

type State = Awaited<ReturnType<BrowserContext['storageState']>>;
const signedIn = new Map<string, State>();

/** Login sekali per akun; seluruh test berasal dari satu IP dan login dibatasi 30 kali per 15 menit. */
export async function open(browser: Browser, username: string, path = '/') {
	const storageState = signedIn.get(username);
	const context = await browser.newContext({ storageState });
	const page = await context.newPage();
	await page.goto(path);
	if (!storageState) {
		await signIn(page, username);
		await page.waitForURL((url) => url.pathname !== '/login');
		signedIn.set(username, await context.storageState());
	}
	return page;
}

export async function create(
	page: Page,
	title: string,
	fill?: (dialog: ReturnType<Page['getByRole']>) => Promise<void>
) {
	await page.getByRole('button', { name: 'Tambah tugas' }).click();
	const dialog = page.getByRole('dialog');
	await dialog.getByLabel('Judul').fill(title);
	await fill?.(dialog);
	await dialog.getByRole('button', { name: 'Buat tugas' }).click();
	await expect(dialog).toHaveCount(0);
}

export const video = fileURLToPath(new URL('fixtures/video.mp4', import.meta.url));

/** Satu-satunya Supervisor terpilih otomatis; lingkungan dengan beberapa Supervisor menyebut namanya. */
export async function chooseReviewer(page: Page) {
	const reviewer = page.getByRole('dialog').getByLabel('Reviewer');
	const name = process.env.E2E_REVIEWER;
	if (name) await reviewer.selectOption({ label: name });
	await expect(reviewer).not.toHaveValue('');
}

/** Mengunggah video kecil pada halaman detail tugas Konten. */
export async function attachVideo(page: Page) {
	const files = page.getByRole('region', { name: 'File hasil kerja' });
	await files.getByLabel('Pilih video').setInputFiles(video);
	await expect(files.getByText('video.mp4').first()).toBeVisible();
	await expect(files.getByRole('progressbar')).toHaveCount(0);
}
