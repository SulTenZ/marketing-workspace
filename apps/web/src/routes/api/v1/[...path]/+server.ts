import { API_ORIGIN } from '$app/env/private';
import { proxy } from '#lib/server/proxy.js';
import type { RequestHandler } from './$types';

export const fallback: RequestHandler = ({ request }) => proxy(request, API_ORIGIN);
