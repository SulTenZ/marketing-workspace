import { expect, test, type Page } from '@playwright/test';
import { attachVideo, chooseReviewer, create, open } from './session';

const run = `r${Date.now().toString(36)}`;
const content = (dialog: ReturnType<Page['getByRole']>) =>
	dialog.getByLabel('Tipe tugas').selectOption('content');
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });

test('konten Staff melewati revisi lalu disetujui Supervisor', async ({ browser }) => {
	const title = `Reels ${run}`;
	const staff = await open(browser, 'staff', '/tasks');
	await create(staff, title, async (dialog) => {
		await content(dialog);
		await expect(dialog.getByText('harus disetujui Supervisor')).toBeVisible();
	});
	await staff.getByRole('link', { name: title }).click();
	await button(staff, 'Mulai').click();
	await expect(button(staff, 'Minta Review')).toBeVisible();
	await expect(button(staff, 'Tandai Selesai')).toHaveCount(0);
	const send = async () => {
		await button(staff, 'Minta Review').click();
		const dialog = staff.getByRole('dialog');
		await chooseReviewer(staff);
		await dialog.getByRole('button', { name: 'Minta Review' }).click();
		await expect(dialog).toHaveCount(0);
		await expect(staff.getByText('Menunggu Review').first()).toBeVisible();
	};
	await attachVideo(staff);
	await send();
	await expect(button(staff, 'Setujui')).toHaveCount(0);
	await expect(button(staff, 'Ubah')).toHaveCount(0);

	const supervisor = await open(browser, 'supervisor');
	const inbox = supervisor.getByRole('region', { name: 'Perlu dicek' });
	await inbox.getByRole('link', { name: new RegExp(title) }).click();
	await button(supervisor, 'Minta Revisi').click();
	const dialog = supervisor.getByRole('dialog');
	await dialog.getByRole('button', { name: 'Minta Revisi' }).click();
	await expect(dialog.getByText('Wajib diisi.')).toBeVisible();
	await dialog.getByLabel('Catatan revisi').fill('Logonya kekecilan');
	await dialog.getByRole('button', { name: 'Minta Revisi' }).click();
	await expect(dialog).toHaveCount(0);

	await staff.reload();
	const rounds = staff.getByRole('region', { name: 'Review' });
	await expect(rounds.getByText('Logonya kekecilan')).toBeVisible();
	await send();
	await expect(rounds.getByText('Kiriman ke-2')).toBeVisible();

	await supervisor.reload();
	await button(supervisor, 'Setujui').click();
	await expect(supervisor.getByText('disetujui reviewer')).toBeVisible();
	await expect(button(supervisor, 'Setujui')).toHaveCount(0);
	await supervisor.goto('/');
	await expect(supervisor.getByRole('heading', { level: 1 })).toBeVisible();
	await expect(inbox.getByText(title)).toHaveCount(0);
});

test('konten Supervisor boleh langsung selesai atau direview Staff', async ({ browser }) => {
	const title = `Konten sendiri ${run}`;
	const page = await open(browser, 'supervisor', '/tasks');
	await create(page, title, async (dialog) => void (await content(dialog)));
	await page.getByRole('link', { name: title }).click();
	await button(page, 'Mulai').click();
	await expect(button(page, 'Minta Review')).toBeVisible();
	await button(page, 'Tandai Selesai').click();
	await expect(page.getByText('tanpa review')).toBeVisible();
	await button(page, 'Buka Kembali').click();
	const dialog = page.getByRole('dialog');
	await dialog.getByLabel('Alasan').fill('Ada salah ketik');
	await dialog.getByRole('button', { name: 'Buka Kembali' }).click();
	await expect(button(page, 'Tandai Selesai')).toBeVisible();
});

test('papan memindahkan tugas lewat review', async ({ browser }) => {
	const title = `Papan ${run}`;
	const board = `/tasks?view=board&scope=team&q=${encodeURIComponent(title)}`;
	const staff = await open(browser, 'staff', board);
	const column = (page: Page, name: string) => page.getByRole('region', { name });
	const card = (page: Page) => page.getByRole('listitem').filter({ hasText: title });
	await create(staff, title, async (dialog) => void (await content(dialog)));
	// Kolom asal lambat dimuat ulang; kartu tetap hanya tampil sekali.
	await staff.route(/\/tasks\?.*status=todo/, async (route) => {
		await new Promise((resolve) => setTimeout(resolve, 700));
		await route.continue();
	});
	await card(staff).dragTo(column(staff, 'Dikerjakan'));
	await expect(column(staff, 'Dikerjakan').getByText(title)).toBeVisible();
	await card(staff).dragTo(column(staff, 'Selesai'));
	await expect(staff.getByText('harus disetujui Supervisor')).toBeVisible();
	const detail = await staff.context().newPage();
	await detail.goto((await card(staff).getByRole('link').first().getAttribute('href'))!);
	await attachVideo(detail);
	await detail.close();
	await staff.reload();
	const send = async () => {
		await card(staff).dragTo(column(staff, 'Menunggu Review'));
		await chooseReviewer(staff);
		await staff.getByRole('dialog').getByRole('button', { name: 'Minta Review' }).click();
		await expect(column(staff, 'Menunggu Review').getByText(title)).toBeVisible();
	};
	await send();
	// Bagi penanggung jawab, menarik kembali berarti membatalkan review.
	await card(staff).dragTo(column(staff, 'Dikerjakan'));
	const cancel = staff.getByRole('dialog');
	await cancel.getByLabel('Alasan').fill('Salah versi');
	await cancel.getByRole('button', { name: 'Batalkan Review' }).click();
	await expect(column(staff, 'Dikerjakan').getByText(title)).toBeVisible();
	await send();

	const supervisor = await open(browser, 'supervisor', board);
	await card(supervisor).dragTo(column(supervisor, 'Dikerjakan'));
	const revise = supervisor.getByRole('dialog');
	await expect(revise.getByLabel('Catatan revisi')).toBeVisible();
	await revise.getByRole('button', { name: 'Batal', exact: true }).click();
	await card(supervisor).dragTo(column(supervisor, 'Selesai'));
	await expect(column(supervisor, 'Selesai').getByText(title)).toBeVisible();
});
