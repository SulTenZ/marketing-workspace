import { expect, test, type Page } from '@playwright/test';
import { chooseReviewer, create, open, video } from './session';

const run = `f${Date.now().toString(36)}`;
const png = Buffer.from(
	'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
	'base64'
);
const files = (page: Page) => page.getByRole('region', { name: 'File hasil kerja' });

async function task(page: Page, title: string, kind: string) {
	await create(
		page,
		title,
		async (dialog) => void (await dialog.getByLabel('Tipe tugas').selectOption(kind))
	);
	await page.getByRole('link', { name: title }).click();
	await expect(page.getByRole('heading', { name: title })).toBeVisible();
}

test('Staff mengirim video dan Supervisor menontonnya', async ({ browser }) => {
	const title = `Video ${run}`;
	const staff = await open(browser, 'staff', '/tasks');
	await task(staff, title, 'content');
	await staff.getByRole('button', { name: 'Mulai' }).click();
	await staff.getByRole('button', { name: 'Minta Review', exact: true }).click();
	const dialog = staff.getByRole('dialog');
	await chooseReviewer(staff);
	await dialog.getByRole('button', { name: 'Minta Review' }).click();
	await expect(dialog.getByText('Unggah file hasil kerja')).toBeVisible();
	await dialog.getByRole('button', { name: 'Batal', exact: true }).click();

	// Potongan ditahan agar kemajuan dan pembatalan dapat dilihat.
	const holding: (() => void)[] = [];
	await staff.route(/\/session\/|upload_id=/, async (route) => {
		await new Promise<void>((resolve) => holding.push(resolve));
		await route.continue().catch(() => {});
	});
	await files(staff).getByLabel('Pilih video').setInputFiles(video);
	await expect(files(staff).getByRole('progressbar')).toBeVisible();
	// Mengirim sebelum unggahan selesai berarti reviewer melihat hasil yang belum lengkap.
	await expect(staff.getByRole('button', { name: 'Minta Review', exact: true })).toBeDisabled();
	await files(staff).getByRole('button', { name: 'Batalkan unggahan' }).click();
	await expect(files(staff).getByRole('progressbar')).toHaveCount(0);
	holding.forEach((release) => release());
	await staff.unroute(/\/session\/|upload_id=/);

	// Video sudah sampai di penyimpanan, tetapi jawaban terakhirnya hilang.
	await staff.route(/\/finish$/, (route) => route.abort());
	await files(staff).getByLabel('Pilih video').setInputFiles(video);
	await expect(files(staff).getByRole('button', { name: 'Lanjutkan' })).toBeVisible();
	await expect(staff.getByRole('button', { name: 'Minta Review', exact: true })).toBeDisabled();
	await staff.unroute(/\/finish$/);
	await files(staff).getByRole('button', { name: 'Lanjutkan' }).click();
	await expect(files(staff).getByText('video.mp4').first()).toBeVisible();
	await expect(files(staff).getByRole('progressbar')).toHaveCount(0);

	await staff.getByRole('button', { name: 'Minta Review', exact: true }).click();
	await chooseReviewer(staff);
	await dialog.getByRole('button', { name: 'Minta Review' }).click();
	await expect(dialog).toHaveCount(0);
	await expect(files(staff).getByLabel('Pilih video')).toHaveCount(0);
	await expect(files(staff).getByRole('button', { name: /^Hapus/ })).toHaveCount(0);

	const supervisor = await open(browser, 'supervisor');
	// Google tidak dihubungi saat test; server sendiri tidak boleh mengirim video.
	await supervisor.route('https://drive.google.com/**', (route) =>
		route.fulfill({ contentType: 'text/html', body: '<p>Pemutar tiruan</p>' })
	);
	const served: string[] = [];
	supervisor.on('request', (request) => {
		const { pathname } = new URL(request.url());
		if (pathname.startsWith('/files/')) served.push(pathname);
	});
	await supervisor
		.getByRole('region', { name: 'Perlu dicek' })
		.getByRole('link', { name: new RegExp(title) })
		.click();
	const player = files(supervisor).getByTitle('Pemutar video.mp4');
	await expect(player.contentFrame().getByText('Pemutar tiruan')).toBeVisible();
	const address = /^https:\/\/drive\.google\.com\/file\/d\/([\w-]+)\/preview$/;
	await expect(player).toHaveAttribute('src', address);
	const id = (await player.getAttribute('src'))!.match(address)![1];
	await expect(
		files(supervisor).getByRole('link', { name: 'Buka di Google Drive' })
	).toHaveAttribute('href', `https://drive.google.com/file/d/${id}/view`);
	await expect(files(supervisor).getByRole('link', { name: 'Unduh video.mp4' })).toHaveAttribute(
		'href',
		`https://drive.google.com/uc?export=download&id=${id}`
	);
	expect(served).toEqual([]);
});

test('flyer tampil sebagai gambar, dapat dihapus, dan jenis salah ditolak', async ({ browser }) => {
	const page = await open(browser, 'staff', '/tasks');
	await task(page, `Flyer ${run}`, 'flyer');
	const pick = files(page).getByLabel('Pilih gambar');
	await pick.setInputFiles({
		name: 'catatan.txt',
		mimeType: 'text/plain',
		buffer: Buffer.from('halo')
	});
	await expect(files(page).getByRole('alert')).toContainText('Flyer hanya menerima gambar');
	await pick.setInputFiles({
		name: 'palsu.png',
		mimeType: 'image/png',
		buffer: Buffer.from('<html>')
	});
	await expect(files(page).getByRole('alert')).toContainText('tidak cocok');
	await pick.setInputFiles(
		[1, 2].map((n) => ({ name: `flyer ${n}.png`, mimeType: 'image/png', buffer: png }))
	);
	await expect(files(page).getByRole('img', { name: 'flyer 2.png' })).toBeVisible();
	await expect(files(page).getByRole('alert')).toHaveCount(0);
	await expect
		.poll(() =>
			files(page)
				.getByRole('img', { name: 'flyer 1.png' })
				.evaluate((i: HTMLImageElement) => i.naturalWidth)
		)
		.toBe(1);
	const address = await files(page).getByRole('img', { name: 'flyer 1.png' }).getAttribute('src');
	const stranger = await (await browser.newContext()).newPage();
	expect((await stranger.request.get(address!)).status()).toBe(401);
	page.once('dialog', (dialog) => dialog.accept());
	await files(page).getByRole('button', { name: 'Hapus flyer 1.png' }).click();
	await expect(files(page).getByRole('img')).toHaveCount(1);
});

test('dokumen hanya dapat diunduh dengan nama aslinya, termasuk di layar kecil', async ({
	browser
}) => {
	const page = await open(browser, 'staff', '/tasks');
	const name = `Rekap "like" 🎉 ${'panjang '.repeat(12)}.xlsx`;
	await task(page, `Dokumen ${run}`, 'document');
	await page.setViewportSize({ width: 360, height: 740 });
	await files(page)
		.getByLabel('Pilih dokumen')
		.setInputFiles({
			name,
			mimeType: 'application/octet-stream',
			buffer: Buffer.from('PK\x03\x04isi')
		});
	await expect(files(page).getByRole('link', { name: /^Unduh/ })).toBeVisible();
	await expect(files(page).locator('img, video')).toHaveCount(0);
	const [download] = await Promise.all([
		page.waitForEvent('download'),
		files(page)
			.getByRole('link', { name: /^Unduh/ })
			.click()
	]);
	expect(download.suggestedFilename().normalize()).toContain('Rekap');
	expect(download.suggestedFilename()).toMatch(/🎉.*\.xlsx$/);
	expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
		true
	);
});
