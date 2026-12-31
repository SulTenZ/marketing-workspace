const REQUEST_HEADERS = [
	'accept',
	'content-type',
	'cookie',
	'idempotency-key',
	'if-match',
	'origin',
	'range',
	'x-admin-override-reason',
	'x-csrf-token'
];
const RESPONSE_HEADERS = [
	'accept-ranges',
	'allow',
	'cache-control',
	'content-disposition',
	'content-range',
	'content-type',
	'retry-after',
	'x-content-type-options',
	'x-request-id'
];

/** Meneruskan request ke backend tanpa aturan produk. Hanya header allowlist yang lewat. */
export async function proxy(
	request: Request,
	apiOrigin: string | undefined,
	/** Header milik server web; nilai kosong tidak dikirim. */
	extra: Record<string, string | undefined> = {},
	send: typeof fetch = fetch
): Promise<Response> {
	if (!apiOrigin) return unavailable(503);
	const url = new URL(request.url);
	const headers = new Headers();
	for (const name of REQUEST_HEADERS) {
		const value = request.headers.get(name);
		if (value !== null) headers.set(name, value);
	}
	for (const [name, value] of Object.entries(extra)) {
		if (value) headers.set(name, value);
	}
	let upstream: Response;
	try {
		upstream = await send(apiOrigin + url.pathname + url.search, {
			method: request.method,
			headers,
			body: ['GET', 'HEAD'].includes(request.method) ? undefined : await request.arrayBuffer(),
			redirect: 'manual',
			signal: AbortSignal.any([request.signal, AbortSignal.timeout(20_000)])
		});
	} catch {
		return unavailable(502);
	}
	const forwarded = new Headers();
	for (const name of RESPONSE_HEADERS) {
		const value = upstream.headers.get(name);
		if (value !== null) forwarded.set(name, value);
	}
	// Beberapa Set-Cookie tidak boleh digabung dengan koma.
	for (const cookie of upstream.headers.getSetCookie()) forwarded.append('set-cookie', cookie);
	return new Response(upstream.body, { status: upstream.status, headers: forwarded });
}

function unavailable(status: number): Response {
	return Response.json(
		{
			error: {
				code: 'SERVICE_UNAVAILABLE',
				message: 'Layanan sedang tidak tersedia. Coba lagi sebentar lagi.',
				fields: {},
				request_id: `web_${crypto.randomUUID()}`
			}
		},
		{ status, headers: { 'cache-control': 'no-store' } }
	);
}
