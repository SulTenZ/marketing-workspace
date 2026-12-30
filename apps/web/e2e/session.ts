import type { Browser, Page } from '@playwright/test';

const password = process.env.E2E_PASSWORD!;

export async function signIn(page: Page, username: string, secret = password) {
	await page.getByLabel('Username atau email').fill(username);
	await page.getByLabel('Password').fill(secret);
	await page.getByRole('button', { name: 'Masuk' }).click();
}

export async function open(browser: Browser, username: string, path = '/') {
	const page = await (await browser.newContext()).newPage();
	await page.goto(path);
	await signIn(page, username);
	await page.waitForURL((url) => url.pathname !== '/login');
	return page;
}
