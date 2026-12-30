import { describe, expect, it } from 'vitest';
import { createApiClient } from './client';
import { ApiError } from './errors';

const key = '00000000-0000-0000-0000-000000000001';
const json = (body: unknown, status = 200, headers: Record<string, string> = {}) =>
	new Response(JSON.stringify(body), {
		status,
		headers: { 'Content-Type': 'application/json; charset=utf-8', ...headers }
	});
const session = (csrf_token: string) => json({ data: { csrf_token } });
const failure = (status: number, code: string, headers = {}) =>
	json(
		{ error: { code, message: 'Pesan', fields: { a: 'b' }, request_id: 'req_1' } },
		status,
		headers
	);

/** Client dengan antrean respons; mencatat setiap Request yang benar-benar dikirim. */
function setup(...queue: (Response | Error)[]) {
	const sent: Request[] = [];
	const api = createApiClient({
		origin: 'http://web.test',
		fetch: async (input) => {
			sent.push(input as Request);
			const next = queue.shift();
			if (next instanceof Response) return next;
			throw next;
		}
	});
	return { api, sent, csrf: () => sent.map((request) => request.headers.get('X-CSRF-Token')) };
}

const rename = (api: ReturnType<typeof createApiClient>) =>
	api.PATCH('/admin/users/{id}', {
		params: { path: { id: key }, header: { 'Idempotency-Key': key } },
		body: { expected_version: 1, display_name: 'Baru' }
	});
const caught = (promise: Promise<unknown>) => promise.then(() => null).catch((error) => error);

describe('CSRF', () => {
	it('mengirim token terbaru hanya pada mutasi', async () => {
		const { api, sent, csrf } = setup(session('satu'), json({}), session('dua'), json({}));
		await api.GET('/auth/me');
		await rename(api);
		await api.POST('/auth/change-password', {
			body: { current_password: 'lama', new_password: 'frasa sandi baru' }
		});
		await rename(api);
		expect(csrf()).toEqual([null, 'satu', 'satu', 'dua']);
		expect(sent[1].url).toBe(`http://web.test/api/v1/admin/users/${key}`);
		expect(sent[1].headers.get('Idempotency-Key')).toBe(key);
		expect(sent[1].credentials).toBe('same-origin');
	});

	it('membuang token setelah logout dan sesi berakhir, tetapi tidak setelah 403', async () => {
		const { api, csrf } = setup(
			session('t'),
			failure(403, 'FORBIDDEN'),
			failure(401, 'SESSION_INVALID'),
			json({}),
			session('u'),
			new Response(null, { status: 204 }),
			json({})
		);
		await api.GET('/auth/me');
		await caught(rename(api));
		await caught(rename(api));
		await rename(api);
		await api.GET('/auth/me');
		await api.POST('/auth/logout');
		await rename(api);
		expect(csrf()).toEqual([null, 't', 't', null, null, 'u', null]);
	});

	it('tidak membagi token antar client', async () => {
		const first = setup(session('rahasia'));
		const second = setup(json({}));
		await first.api.GET('/auth/me');
		await rename(second.api);
		expect(second.csrf()).toEqual([null]);
	});
});

describe('error', () => {
	it('mempertahankan detail kontrak dan Retry-After', async () => {
		const { api } = setup(failure(429, 'RATE_LIMITED', { 'Retry-After': '30' }));
		const error = await caught(
			api.POST('/auth/login', { body: { identifier: 'a', password: 'b' } })
		);
		expect(error).toBeInstanceOf(ApiError);
		expect(error).toMatchObject({
			status: 429,
			code: 'RATE_LIMITED',
			message: 'Pesan',
			fields: { a: 'b' },
			requestId: 'req_1',
			retryAfterSeconds: 30,
			isSessionExpired: false
		});
	});

	it('membedakan sesi berakhir dari password salah', async () => {
		const { api } = setup(failure(401, 'SESSION_INVALID'), failure(401, 'INVALID_CREDENTIALS'));
		expect(await caught(api.GET('/auth/me'))).toMatchObject({ isSessionExpired: true });
		expect(
			await caught(api.POST('/auth/login', { body: { identifier: 'a', password: 'b' } }))
		).toMatchObject({ isSessionExpired: false });
	});

	it.each([502, 200])('menolak HTML dari proxy dengan status %i', async (status) => {
		const { api } = setup(
			new Response('<h1>rahasia proxy</h1>', { status, headers: { 'Content-Type': 'text/html' } })
		);
		const error = await caught(api.GET('/users'));
		expect(error).toMatchObject({ status, code: 'UNEXPECTED_RESPONSE' });
		expect(error.message).not.toContain('rahasia');
	});

	it('menormalkan kegagalan jaringan tetapi meneruskan pembatalan', async () => {
		const abort = new DOMException('dibatalkan', 'AbortError');
		const { api } = setup(new TypeError('Failed to fetch'), abort);
		expect(await caught(api.GET('/users'))).toMatchObject({ status: 0, code: 'NETWORK_ERROR' });
		expect(await caught(api.GET('/users'))).toBe(abort);
	});
});
