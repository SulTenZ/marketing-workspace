import { expect, test, type Page } from '@playwright/test';
import { create, open } from './session';

const run = Date.now().toString(36);
const cell = (page: Page, date: string) => page.locator(`[data-date="${date}"]`).first();

async function fillEvent(page: Page, title: string) {
	const dialog = page.getByRole('dialog');
	await dialog.getByLabel('Judul').fill(title);
	return dialog;
}

test('event dibuat dari kalender, dikerjakan lewat tugas, lalu diarsipkan', async ({ browser }) => {
	const title = `Pameran ${run}`;
	const page = await open(browser, 'staff', '/calendar?date=2031-03-01');
	await expect(page.getByRole('heading', { name: 'Maret 2031' })).toBeVisible();
	await expect(page.getByText(/Hijriyah perkiraan/)).toBeVisible();
	await expect(cell(page, '2031-03-01').locator('.hijri')).toHaveAttribute(
		'title',
		/^\d+ \S+ 1452 H \(perkiraan\)$/
	);

	// Browser memakai America/New_York; tanggal yang diklik tidak boleh bergeser.
	await cell(page, '2031-03-31').click();
	const dialog = await fillEvent(page, title);
	await expect(dialog.getByLabel('Tanggal mulai')).toHaveValue('2031-03-31');
	await dialog.getByLabel('Tanggal selesai').fill('2031-04-01');
	await dialog.getByLabel('Kategori').selectOption('promo');
	await dialog.getByLabel('Lokasi (opsional)').fill('Lapangan');
	await dialog.getByRole('button', { name: 'Buat event' }).click();
	await expect(dialog).toHaveCount(0);

	await page
		.getByRole('link', { name: new RegExp(title) })
		.first()
		.click();
	await expect(page.getByRole('heading', { name: title })).toBeVisible();
	await expect(page.getByText('31 Mar – 1 Apr 2031')).toBeVisible();
	await expect(page.getByText('Belum ada tugas', { exact: true })).toBeVisible();

	await create(page, `Desain ${run}`, async (task) => {
		await expect(
			task.getByLabel('Event terkait (opsional)').locator('option:checked')
		).toContainText(title);
		await task.getByLabel('Tenggat (opsional)').fill('2031-03-20');
	});
	await expect(page.getByText('0 dari 1 tugas selesai')).toBeVisible();

	await page.getByRole('button', { name: 'Ubah' }).click();
	await dialog.getByLabel('Seharian').uncheck();
	await dialog.getByLabel('Tanggal selesai').fill('2031-03-31');
	await dialog.getByLabel('Jam mulai (WITA)').fill('23:00');
	await dialog.getByLabel('Jam selesai (WITA)').fill('22:00');
	await dialog.getByRole('button', { name: 'Simpan' }).click();
	await expect(dialog.getByText('Waktu selesai harus setelah waktu mulai.')).toBeVisible();
	await dialog.getByLabel('Jam selesai (WITA)').fill('23:45');
	await dialog.getByRole('button', { name: 'Simpan' }).click();
	await expect(page.getByText(/31 Mar 2031.*23\.00.23\.45 WITA/)).toBeVisible();

	// Kembali ke bulan yang sama; event dan tenggat tugas berada pada hari WITA-nya.
	await page.getByRole('link', { name: '← Kalender' }).click();
	await expect(page.getByRole('heading', { name: 'Maret 2031' })).toBeVisible();
	await expect(
		cell(page, '2031-03-31').getByRole('link', { name: new RegExp(title) })
	).toBeVisible();
	const deadline = cell(page, '2031-03-20').getByRole('link', {
		name: new RegExp(`Desain ${run}`)
	});
	await expect(deadline).toBeVisible();
	await page.getByLabel('Kategori').selectOption('task');
	await expect(page.getByRole('link', { name: new RegExp(title) })).toHaveCount(0);
	await deadline.click();
	await page.getByRole('link', { name: title }).click();

	await page.getByRole('button', { name: 'Arsipkan' }).click();
	await dialog.getByLabel('Alasan').fill('Batal');
	await dialog.getByRole('button', { name: 'Arsipkan' }).click();
	await expect(page.getByText(/Event ini diarsipkan/)).toBeVisible();
	await page.getByRole('link', { name: new RegExp(`Desain ${run}`) }).click();
	await expect(page.getByText(`${title} (diarsipkan)`)).toBeVisible();

	await page.goto('/calendar?date=2031-03-01');
	await expect(page.getByRole('link', { name: new RegExp(`Desain ${run}`) })).toBeVisible();
	await expect(page.getByRole('link', { name: new RegExp(title) })).toHaveCount(0);
	await page.getByText('Event diarsipkan').click();
	await page.getByRole('link', { name: new RegExp(title) }).click();
	await page.getByRole('button', { name: 'Pulihkan' }).click();
	await dialog.getByLabel('Alasan').fill('Jadi lagi');
	await dialog.getByRole('button', { name: 'Pulihkan' }).click();
	await expect(page.getByRole('button', { name: 'Ubah' })).toBeVisible();
});

test('tampilan minggu memakai jam WITA dan event terdekat ada di Beranda', async ({ browser }) => {
	const title = `Rapat ${run}`;
	const page = await open(browser, 'supervisor');
	await page.getByRole('button', { name: 'Tambah event' }).click();
	const dialog = await fillEvent(page, title);
	const today = await dialog.getByLabel('Tanggal mulai').inputValue();
	expect(today).toBe(new Date(Date.now() + 8 * 3600_000).toISOString().slice(0, 10));
	await dialog.getByRole('button', { name: 'Buat event' }).click();
	const upcoming = page.getByRole('region', { name: 'Event terdekat' });
	await expect(upcoming.getByRole('listitem').filter({ hasText: title })).toContainText(
		'Sedang berlangsung'
	);

	await page.getByRole('link', { name: 'Kalender' }).first().click();
	await page.getByRole('button', { name: 'Minggu', exact: true }).click();
	await expect(page).toHaveURL(/view=week/);
	await expect(page.getByRole('link', { name: new RegExp(title) })).toBeVisible();
	await page.getByRole('button', { name: 'Berikutnya' }).click();
	await expect(page.getByRole('link', { name: new RegExp(title) })).toHaveCount(0);
	await page.getByRole('button', { name: 'Hari ini' }).click();
	await page.getByRole('link', { name: new RegExp(title) }).click();
	await expect(page.getByRole('heading', { name: title })).toBeVisible();
	const path = new URL(page.url()).pathname;

	// Klik slot jam mengisi jam WITA yang sama walau perangkat berada di zona lain.
	await page.goto('/calendar?view=week&date=2031-06-02');
	await expect(page.locator('.hijri')).toHaveCount(7);
	const slot = page.locator('[data-time="09:00:00"]').last();
	await slot.scrollIntoViewIfNeeded();
	const column = (await page.locator('[data-date="2031-06-04"]').last().boundingBox())!;
	const row = (await slot.boundingBox())!;
	await page.mouse.click(column.x + column.width / 2, row.y + 5);
	await expect(dialog.getByLabel('Tanggal mulai')).toHaveValue('2031-06-04');
	await expect(dialog.getByLabel('Jam mulai (WITA)')).toHaveValue('09:00');
	await expect(dialog.getByLabel('Jam selesai (WITA)')).toHaveValue('10:00');

	const staff = await open(browser, 'staff', path);
	await expect(staff.getByRole('heading', { name: title })).toBeVisible();
	await expect(staff.getByRole('button', { name: 'Ubah' })).toHaveCount(0);
	await expect(staff.getByRole('button', { name: 'Arsipkan' })).toHaveCount(0);
});

test('perubahan event yang bentrok tidak membuang isian', async ({ browser }) => {
	const title = `Bentrok ${run}`;
	const page = await open(browser, 'staff', '/calendar?date=2031-05-01');
	await cell(page, '2031-05-14').click();
	const dialog = await fillEvent(page, title);
	await dialog.getByRole('button', { name: 'Buat event' }).click();
	await page.getByRole('link', { name: new RegExp(title) }).click();
	await expect(page.getByRole('heading', { name: title })).toBeVisible();
	const other = await page.context().newPage();
	await other.goto(page.url());

	await page.getByRole('button', { name: 'Ubah' }).click();
	await dialog.getByLabel('Lokasi (opsional)').fill('Aula');
	await other.getByRole('button', { name: 'Ubah' }).click();
	const second = other.getByRole('dialog');
	await second.getByLabel('Deskripsi (opsional)').fill('Dari tab lain');
	await second.getByRole('button', { name: 'Simpan' }).click();
	await expect(second).toHaveCount(0);

	await dialog.getByRole('button', { name: 'Simpan' }).click();
	await dialog.getByRole('button', { name: /Muat data terbaru/ }).click();
	await expect(dialog.getByLabel('Deskripsi (opsional)')).toHaveValue('Dari tab lain');
	await dialog.getByRole('button', { name: 'Simpan' }).click();
	await expect(dialog).toHaveCount(0);
	await expect(page.getByText('Aula')).toBeVisible();
	await expect(page.getByText('Dari tab lain')).toBeVisible();
});
