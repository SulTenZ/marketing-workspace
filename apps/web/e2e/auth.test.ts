import { expect, test, type Browser, type Page } from '@playwright/test';

const password = process.env.E2E_PASSWORD!;

async function signIn(page: Page, username: string, secret = password) {
	await page.getByLabel('Username atau email').fill(username);
	await page.getByLabel('Password').fill(secret);
	await page.getByRole('button', { name: 'Masuk' }).click();
}

async function open(browser: Browser, username: string, path = '/') {
	const page = await (await browser.newContext()).newPage();
	await page.goto(path);
	await signIn(page, username);
	await page.waitForURL((url) => url.pathname !== '/login');
	return page;
}

test('login kembali ke halaman tujuan dan menolak situs lain', async ({ page }) => {
	const problems: string[] = [];
	page.on('console', (message) => {
		// 401 dari auth/me sebelum login memang diharapkan.
		if (message.type() === 'error' && !message.text().includes('401'))
			problems.push(message.text());
	});
	await page.goto('/settings/profile');
	await expect(page).toHaveURL('/login?next=%2Fsettings%2Fprofile');
	await signIn(page, 'staff', 'password yang salah');
	await expect(page.getByRole('alert')).toContainText('password salah');
	await signIn(page, 'staff');
	await expect(page.getByRole('heading', { name: 'Profil' })).toBeVisible();
	const secure = page.url().startsWith('https:');
	const cookie = (await page.context().cookies()).find(
		({ name }) => name === (secure ? '__Host-um_session' : 'um_session')
	);
	expect(cookie).toMatchObject({ httpOnly: true, sameSite: 'Lax', path: '/', secure });
	expect(await page.evaluate(() => localStorage.length + sessionStorage.length)).toBe(0);

	await page.getByRole('button', { name: 'Keluar' }).click();
	await expect(page).toHaveURL('/login');
	await page.goto('/login?next=/..//example.invalid');
	await signIn(page, 'staff');
	await expect(page).toHaveURL('/');
	expect(problems).toEqual([]);
});

test('dua peran berjalan bersamaan; akun baru wajib mengganti password', async ({ browser }) => {
	const supervisor = await open(browser, 'supervisor', '/settings/users');
	const staff = await open(browser, 'staff');
	await expect(staff.getByRole('link', { name: 'Pengguna' })).toHaveCount(0);
	await staff.goto('/settings/users');
	await expect(staff.getByRole('heading', { name: 'Tidak ada akses' })).toBeVisible();

	await supervisor.getByRole('button', { name: 'Tambah pengguna' }).click();
	const dialog = supervisor.getByRole('dialog');
	await dialog.getByLabel('Nama tampilan').fill('Pengguna Baru');
	await dialog.getByLabel('Username').fill('staff');
	await dialog.getByLabel('Password sementara').fill('lima5');
	await dialog.getByRole('button', { name: 'Buat akun' }).click();
	await expect(dialog.getByText('Password harus 6 sampai 128 karakter.')).toBeVisible();
	await dialog.getByLabel('Password sementara').fill('sementara sekali');
	await dialog.getByRole('button', { name: 'Buat akun' }).click();
	await expect(dialog.getByText('Sudah dipakai akun lain.')).toBeVisible();
	await dialog.getByLabel('Username').fill('baru');
	await dialog.getByRole('button', { name: 'Buat akun' }).click();
	await expect(dialog).toHaveCount(0);
	await expect(supervisor.getByRole('button', { name: 'Ubah Pengguna Baru' })).toBeVisible();

	const fresh = await (await browser.newContext()).newPage();
	await fresh.goto('/');
	await signIn(fresh, 'baru', 'sementara sekali');
	await expect(fresh).toHaveURL('/change-password');
	await fresh.goto('/settings/profile');
	await expect(fresh).toHaveURL('/change-password');
	await fresh.getByLabel('Password saat ini').fill('sementara sekali');
	await fresh.getByLabel('Password baru', { exact: true }).fill('frasa milik sendiri');
	await fresh.getByLabel('Ulangi password baru').fill('frasa milik sendiri');
	await fresh.getByRole('button', { name: 'Ganti password' }).click();
	await expect(fresh.getByRole('heading', { name: 'Halo, Pengguna Baru' })).toBeVisible();

	// Nonaktif langsung mengeluarkan pengguna; sesi Staff lain tidak terganggu.
	await supervisor.reload();
	await supervisor.getByRole('button', { name: 'Ubah Pengguna Baru' }).click();
	await supervisor.getByLabel('Status akun').selectOption('inactive');
	await supervisor.getByRole('button', { name: 'Simpan' }).click();
	await expect(supervisor.getByText('Nonaktif', { exact: true })).toBeVisible();
	await fresh.reload();
	await expect(fresh).toHaveURL('/login?next=%2F');
	await staff.goto('/settings/profile');
	await expect(staff.getByText('Staff Contoh').last()).toBeVisible();
});

test('pengaturan tersimpan, riwayat memakai WITA, dan konflik dapat dipulihkan', async ({
	browser
}) => {
	const first = await open(browser, 'supervisor', '/settings/workspace');
	const second = await open(browser, 'supervisor', '/settings/workspace');
	await expect(second.getByLabel('Jam default (WITA)')).toHaveValue('09:00');
	await first.getByLabel('Jam default (WITA)').fill('08:30');
	await first.getByRole('button', { name: 'Simpan' }).click();
	await expect(first.getByText('Jam reminder disimpan.')).toBeVisible();

	await second.getByLabel('Jam default (WITA)').fill('10:00');
	await second.getByRole('button', { name: 'Simpan' }).click();
	await expect(second.getByRole('alert')).toContainText('sudah diubah');
	await second.getByRole('button', { name: 'Muat data terbaru' }).click();
	await expect(second.getByLabel('Jam default (WITA)')).toHaveValue('08:30');

	await first.getByRole('button', { name: 'Segarkan' }).click();
	const row = first.getByRole('row', { name: /Mengubah jam reminder/ });
	await expect(row).toContainText('Supervisor Contoh');
	const hour = new Intl.DateTimeFormat('id-ID', {
		timeZone: 'Asia/Makassar',
		hour: '2-digit',
		hour12: false
	}).format();
	await expect(row).toContainText(`${hour}.`);
	await expect(row).toContainText('WITA');
});

test('dialog dapat dipakai dengan keyboard dan memperingatkan isian', async ({ browser }) => {
	const page = await open(browser, 'supervisor', '/settings/users');
	const trigger = page.getByRole('button', { name: 'Tambah pengguna' });
	await trigger.press('Enter');
	await page.getByLabel('Nama tampilan').fill('Belum disimpan');
	page.once('dialog', (dialog) => dialog.dismiss());
	await page.keyboard.press('Escape');
	await expect(page.getByRole('dialog')).toBeVisible();
	page.once('dialog', (dialog) => dialog.accept());
	await page.keyboard.press('Escape');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await expect(trigger).toBeFocused();
});

for (const [name, width] of [
	['mobile', 360],
	['desktop', 1440]
] as const) {
	test(`tampilan ${name} tidak melebar`, async ({ browser }, info) => {
		const page = await open(browser, 'supervisor');
		await page.setViewportSize({ width, height: 800 });
		for (const path of ['/', '/settings/profile', '/settings/users', '/settings/workspace']) {
			await page.goto(path);
			await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
			await expect(page.getByRole('navigation')).toHaveCount(1);
			await page.waitForLoadState('networkidle');
			expect(
				await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
				path
			).toBe(true);
			await page.screenshot({ path: info.outputPath(`${path.replaceAll('/', '_')}.png`) });
		}
	});
}
