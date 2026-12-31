import { expect, test, type Page } from '@playwright/test';
import { open } from './session';

// Judul unik agar dapat dijalankan berulang pada database yang sama.
const run = Date.now().toString(36);

async function create(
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

for (const username of ['supervisor', 'staff']) {
	test(`${username} membuat, mengerjakan, dan menyelesaikan tugasnya sendiri`, async ({
		browser
	}) => {
		const title = `Konten ${username} ${run}`;
		const page = await open(browser, username);
		await create(page, title, async (dialog) => {
			await dialog.getByLabel('Deskripsi (opsional)').fill('Baris satu\n<b>bukan HTML</b>');
			await dialog.getByLabel('Prioritas').selectOption('high');
			await dialog.getByLabel('Tenggat (opsional)').fill('2030-01-01');
			await dialog.getByLabel('Jam WITA (opsional)').fill('00:30');
		});
		await page
			.getByRole('link', { name: new RegExp(title) })
			.first()
			.click();
		await expect(page.getByRole('heading', { name: title })).toBeVisible();
		await expect(page.getByText(/1 Jan 2030.*00\.30 WITA/)).toBeVisible();
		await expect(page.getByText('<b>bukan HTML</b>')).toBeVisible();

		await page.getByLabel('Item baru').fill('Tulis caption');
		await page.getByRole('button', { name: 'Tambah item' }).click();
		await page.getByLabel('Nama link').fill('Draf');
		await page.getByLabel('Alamat link').fill('https://example.com/draf');
		await page.getByRole('button', { name: 'Tambah link' }).click();
		const link = page.getByRole('link', { name: /^Draf/ });
		await expect(link).toHaveAttribute('rel', 'noopener noreferrer');

		await page.getByRole('button', { name: 'Mulai' }).click();
		await page.getByRole('button', { name: 'Tandai Selesai' }).click();
		await expect(page.locator('[data-sonner-toast]', { hasText: 'Tulis caption' })).toBeVisible();
		await page.getByRole('checkbox', { name: 'Tulis caption' }).check();
		await expect(page.getByText('1 dari 1 selesai')).toBeVisible();
		await page.getByRole('button', { name: 'Tandai Selesai' }).click();
		await expect(page.getByText('tanpa review')).toBeVisible();
		await expect(page.getByRole('button', { name: 'Tandai Selesai' })).toHaveCount(0);
		await expect(page.getByRole('button', { name: 'Ubah' })).toHaveCount(0);

		await page.getByLabel('Tulis komentar').fill('Sudah tayang');
		await page.getByRole('button', { name: 'Kirim komentar' }).click();
		await expect(page.getByRole('listitem').filter({ hasText: 'Sudah tayang' })).toBeVisible();
		await page.getByRole('button', { name: /^Ubah komentar/ }).click();
		await page.getByLabel('Ubah komentar', { exact: true }).fill('Tayang jam 9');
		await page.getByRole('button', { name: 'Simpan komentar' }).click();
		const edited = page.getByRole('listitem').filter({ hasText: 'Tayang jam 9' });
		await expect(edited).toContainText('diedit');
		page.once('dialog', (dialog) => dialog.accept());
		await edited.getByRole('button', { name: /^Hapus komentar/ }).click();
		await expect(edited).toHaveCount(0);
	});
}

test('hak akses dan arsip mengikuti pemilik tugas', async ({ browser }) => {
	const title = `Milik Supervisor ${run}`;
	const supervisor = await open(browser, 'supervisor', '/tasks');
	const staff = await open(browser, 'staff', '/tasks');
	await create(supervisor, title);
	await supervisor.getByRole('link', { name: title }).click();
	await expect(supervisor.getByRole('heading', { name: title })).toBeVisible();
	const path = new URL(supervisor.url()).pathname;

	await staff.getByLabel('Cari').fill(title);
	await staff.getByLabel('Cari').press('Enter');
	await expect(staff.getByText('Tidak ada tugas yang cocok.')).toBeVisible();
	await staff.getByRole('button', { name: 'Semua Tugas' }).click();
	await staff.getByRole('link', { name: title }).click();
	await expect(staff.getByRole('heading', { name: title })).toBeVisible();
	for (const name of ['Ubah', 'Mulai', 'Arsipkan', 'Tambah item'])
		await expect(staff.getByRole('button', { name })).toHaveCount(0);
	await expect(staff.getByRole('button', { name: 'Kirim komentar' })).toBeVisible();
	await staff.getByRole('link', { name: /Semua tugas/ }).click();
	await expect(staff).toHaveURL(/scope=team/);

	await supervisor.getByRole('button', { name: 'Arsipkan' }).click();
	const dialog = supervisor.getByRole('dialog');
	await dialog.getByLabel('Alasan').fill('Batal tayang');
	await dialog.getByRole('button', { name: 'Arsipkan' }).click();
	await expect(supervisor.getByText('hanya dapat dibaca')).toBeVisible();
	await expect(supervisor.getByText('Alasan: Batal tayang')).toBeVisible();
	await staff.goto(path);
	await expect(staff.getByText('hanya dapat dibaca')).toBeVisible();
	await supervisor.getByRole('button', { name: 'Pulihkan' }).click();
	await dialog.getByLabel('Alasan').fill('Jadi tayang');
	await dialog.getByRole('button', { name: 'Pulihkan' }).click();
	await expect(supervisor.getByRole('button', { name: 'Ubah' })).toBeVisible();
});

test('konflik versi mempertahankan isian dan menampilkan data terbaru', async ({ browser }) => {
	const title = `Konflik ${run}`;
	const first = await open(browser, 'staff', '/tasks');
	await create(first, title);
	await first.getByRole('link', { name: title }).click();
	await expect(first.getByRole('heading', { name: title })).toBeVisible();
	// Supervisor mengubah tugas orang lain wajib memberi alasan.
	const second = await open(browser, 'supervisor', new URL(first.url()).pathname);
	await first.getByRole('button', { name: 'Ubah' }).click();
	await second.getByRole('button', { name: 'Ubah' }).click();
	const theirs = second.getByRole('dialog');
	await theirs.getByLabel('Judul').fill(`${title} versi Supervisor`);
	await theirs.getByLabel('Prioritas').selectOption('low');
	await theirs.getByRole('button', { name: 'Simpan' }).click();
	await expect(theirs.getByRole('alert')).toBeVisible();
	await theirs.getByLabel('Alasan perubahan').fill('Penyesuaian brief');
	await theirs.getByRole('button', { name: 'Simpan' }).click();
	await expect(theirs).toHaveCount(0);

	const mine = first.getByRole('dialog');
	await mine.getByLabel('Judul').fill(`${title} versi Staff`);
	await mine.getByRole('button', { name: 'Simpan' }).click();
	await mine.getByRole('button', { name: /Muat data terbaru/ }).click();
	await expect(mine.getByText(`Di server sekarang: ${title} versi Supervisor`)).toBeVisible();
	await expect(mine.getByLabel('Judul')).toHaveValue(`${title} versi Staff`);
	await expect(mine.getByLabel('Prioritas')).toHaveValue('low');
	await mine.getByRole('button', { name: 'Simpan' }).click();
	await expect(first.getByRole('heading', { name: `${title} versi Staff` })).toBeVisible();
	await expect(first.getByText('Prioritas Rendah')).toBeVisible();
});

test('papan dapat dipakai dengan drag maupun keyboard', async ({ browser }) => {
	const title = `Papan ${run}`;
	const page = await open(browser, 'staff', `/tasks?view=board&q=${encodeURIComponent(title)}`);
	await create(page, title);
	const column = (name: string) => page.getByRole('region', { name });
	const card = page.getByRole('listitem').filter({ hasText: title });

	await card.dragTo(column('Selesai'));
	await expect(page.getByText('Mulai tugas dahulu')).toBeVisible();
	await expect(column('Belum Dimulai').getByText(title)).toBeVisible();
	await card.dragTo(column('Dikerjakan'));
	await expect(column('Dikerjakan').getByText(title)).toBeVisible();

	await page.getByRole('button', { name: `Kembalikan ke Belum Dimulai: ${title}` }).press('Enter');
	const dialog = page.getByRole('dialog');
	await dialog.getByLabel('Alasan').fill('Menunggu materi');
	await dialog.getByLabel('Alasan').press('Tab');
	await dialog.getByRole('button', { name: 'Kembalikan ke Belum Dimulai' }).press('Enter');
	await expect(column('Belum Dimulai').getByText(title)).toBeVisible();
	await page.getByRole('button', { name: `Mulai: ${title}` }).press('Enter');
	await expect(column('Dikerjakan').getByText(title)).toBeVisible();
	await card.dragTo(column('Selesai'));
	await expect(column('Selesai').getByText(title)).toBeVisible();
});

test('Beranda menghitung tugas dan membuka daftar yang sesuai', async ({ browser }) => {
	const page = await open(browser, 'staff');
	const todo = page.getByRole('link', { name: /^Belum Dimulai/ });
	const count = async () => Number((await todo.innerText()).replace(/\D/g, ''));
	await expect(todo).toBeVisible();
	const before = await count();
	await create(page, `Hitungan ${run}`);
	await expect.poll(count).toBe(before + 1);
	await todo.click();
	await expect(page).toHaveURL('/tasks?status=todo');
	await expect(page.getByRole('link', { name: `Hitungan ${run}` })).toBeVisible();
	await expect(page.getByLabel('Status')).toHaveValue('todo');
});

for (const width of [360, 1440]) {
	test(`halaman tugas pada lebar ${width} tidak melebar`, async ({ browser }, info) => {
		const page = await open(browser, 'supervisor');
		await page.setViewportSize({ width, height: 800 });
		const long = `${'Panjang'.repeat(18)}${run}${width}`;
		await create(page, long);
		await page.getByRole('link', { name: long }).first().click();
		await expect(page.getByRole('heading', { name: long })).toBeVisible();
		const detail = new URL(page.url()).pathname;
		for (const path of ['/', '/tasks?scope=team', '/tasks?scope=team&view=board', detail]) {
			await page.goto(path);
			await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
			await page.waitForLoadState('networkidle');
			expect(
				await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
				path
			).toBe(true);
			const name = path === detail ? 'detail' : path.replaceAll(/\W/g, '_');
			await page.screenshot({ path: info.outputPath(`${name}.png`), fullPage: true });
		}
	});
}
