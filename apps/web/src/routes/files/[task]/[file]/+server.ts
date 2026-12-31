import { API_BYPASS_SECRET, API_ORIGIN, PROXY_SECRET } from '$app/env/private';
import { proxy } from '#lib/server/proxy.js';
import { stitch } from '#lib/server/ranges.js';
import type { RequestHandler } from './$types';

/** Isi file untuk <img> dan unduhan. Video dibuka langsung dari Google. API memeriksa sesi pada setiap potongan. */
export const GET: RequestHandler = ({ request, params, url, getClientAddress }) => {
	const path = `/api/v1/tasks/${encodeURIComponent(params.task)}/files/${encodeURIComponent(params.file)}/content`;
	const target = new URL(path, url);
	if (url.searchParams.get('download') === '1') target.search = '?download=1';
	const extra = {
		'x-um-client-ip': PROXY_SECRET && getClientAddress(),
		'x-um-proxy-secret': PROXY_SECRET,
		'x-vercel-protection-bypass': API_BYPASS_SECRET
	};
	return stitch(
		(from, to) =>
			proxy(
				new Request(target, {
					headers: { cookie: request.headers.get('cookie') ?? '', range: `bytes=${from}-${to}` },
					signal: request.signal
				}),
				API_ORIGIN,
				extra
			),
		request.headers.get('range'),
		// Isi file tidak pernah berubah, sehingga ID-nya cukup sebagai penanda versi.
		`"${params.file}"`,
		request.headers.get('if-range')
	);
};
