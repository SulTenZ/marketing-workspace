import createClient, { type Middleware } from 'openapi-fetch';
import { ApiError, toApiError, unexpectedResponse } from './errors';
import type { paths } from './generated/schema';

const SAFE_METHODS = ['GET', 'HEAD', 'OPTIONS'];
const TOKEN_PATHS = ['/auth/login', '/auth/me', '/auth/change-password'];

/**
 * Satu-satunya jalur HTTP frontend. Setiap kegagalan dilempar sebagai ApiError.
 *
 * Token CSRF hidup di closure, bukan variabel modul: buat client di browser, atau
 * per request bila di server, agar token tidak terbagi antar pengguna saat SSR.
 */
export function createApiClient(
	options: { origin?: string; fetch?: typeof fetch; onSessionExpired?: () => void } = {}
) {
	let csrfToken: string | null = null;

	const middleware: Middleware = {
		onRequest({ request }) {
			if (csrfToken && !SAFE_METHODS.includes(request.method)) {
				request.headers.set('X-CSRF-Token', csrfToken);
			}
			return request;
		},
		async onResponse({ response, schemaPath }) {
			if (!response.ok) {
				const error = await toApiError(response);
				if (error.isSessionExpired) {
					csrfToken = null;
					options.onSessionExpired?.();
				}
				throw error;
			}
			if (schemaPath === '/auth/logout') csrfToken = null;
			if (response.status === 204) return;
			if (!response.headers.get('Content-Type')?.startsWith('application/json')) {
				throw unexpectedResponse(response.status, response.headers.get('X-Request-ID'));
			}
			if (TOKEN_PATHS.includes(schemaPath)) {
				csrfToken = (await response.clone().json()).data.csrf_token;
			}
		},
		onError({ error }) {
			// Pembatalan oleh pemanggil (pindah halaman) bukan kegagalan jaringan.
			if (error instanceof DOMException && error.name === 'AbortError') return;
			return new ApiError(0, 'NETWORK_ERROR', 'Tidak dapat terhubung. Periksa koneksi Anda.');
		}
	};

	const client = createClient<paths>({
		baseUrl: `${options.origin ?? ''}/api/v1`,
		credentials: 'same-origin',
		cache: 'no-store',
		fetch: options.fetch
	});
	client.use(middleware);
	return client;
}
