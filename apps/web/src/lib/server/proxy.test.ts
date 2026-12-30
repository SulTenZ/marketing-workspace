import { describe, expect, it } from 'vitest';
import { proxy } from './proxy';

const origin = 'https://api.test';

describe('proxy', () => {
	it('mempertahankan method, path, query, body, cookie, dan setiap Set-Cookie', async () => {
		let sent: { url: string; init: RequestInit } | undefined;
		const response = await proxy(
			new Request('https://web.test/api/v1/admin/users/a%2Fb?limit=2&q=x%20y', {
				method: 'PATCH',
				body: '{"a":1}',
				headers: {
					cookie: 'um_session=t',
					'content-type': 'application/json',
					'x-csrf-token': 'c',
					'if-match': '"3"',
					'x-forwarded-for': '192.0.2.1',
					'x-real-ip': '192.0.2.1',
					'x-um-client-ip': '192.0.2.9'
				}
			}),
			origin,
			{ 'x-um-client-ip': '192.0.2.1', 'x-kosong': undefined },
			async (url, init) => {
				sent = { url: String(url), init: init! };
				const headers = new Headers({ 'x-request-id': 'req_1', 'x-internal': 'rahasia' });
				headers.append('set-cookie', 'a=1; Expires=Wed, 30 Dec 2026 00:00:00 GMT');
				headers.append('set-cookie', 'b=2');
				return new Response('{"error":{}}', { status: 409, headers });
			}
		);
		const headers = new Headers(sent!.init.headers);
		expect(sent!.url).toBe('https://api.test/api/v1/admin/users/a%2Fb?limit=2&q=x%20y');
		expect(sent!.init.method).toBe('PATCH');
		expect(new TextDecoder().decode(sent!.init.body as ArrayBuffer)).toBe('{"a":1}');
		expect(headers.get('cookie')).toBe('um_session=t');
		expect(headers.get('x-csrf-token')).toBe('c');
		expect(headers.get('if-match')).toBe('"3"');
		expect(headers.get('x-forwarded-for') ?? headers.get('x-real-ip')).toBeNull();
		expect(headers.get('x-um-client-ip')).toBe('192.0.2.1');
		expect(headers.has('x-kosong')).toBe(false);
		expect(response.status).toBe(409);
		expect(response.headers.getSetCookie()).toHaveLength(2);
		expect(response.headers.get('x-request-id')).toBe('req_1');
		expect(response.headers.get('x-internal')).toBeNull();
	});

	it('meneruskan 204 tanpa body', async () => {
		const request = new Request('https://web.test/api/v1/auth/logout', { method: 'POST' });
		const response = await proxy(
			request,
			origin,
			{},
			async () => new Response(null, { status: 204 })
		);
		expect(response.status).toBe(204);
	});

	it.each([
		[undefined, 503],
		[origin, 502]
	])('memberi error terstruktur saat backend %s tidak tersedia', async (target, status) => {
		const response = await proxy(
			new Request('https://web.test/api/v1/users'),
			target,
			{},
			async () => {
				throw new TypeError('rahasia jaringan');
			}
		);
		expect(response.status).toBe(status);
		expect(JSON.stringify(await response.json())).not.toContain('rahasia');
	});
});
