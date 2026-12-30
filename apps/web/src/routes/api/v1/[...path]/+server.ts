import { API_BYPASS_SECRET, API_ORIGIN, PROXY_SECRET } from '$app/env/private';
import { proxy } from '#lib/server/proxy.js';
import type { RequestHandler } from './$types';

export const fallback: RequestHandler = ({ request, getClientAddress }) =>
	proxy(request, API_ORIGIN, {
		'x-um-client-ip': PROXY_SECRET && getClientAddress(),
		'x-um-proxy-secret': PROXY_SECRET,
		'x-vercel-protection-bypass': API_BYPASS_SECRET
	});
