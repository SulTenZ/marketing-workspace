import type { components } from './generated/schema';

type ErrorBody = components['schemas']['Error']['error'];

/** Satu bentuk error untuk semua kegagalan API. status 0 berarti jaringan gagal. */
export class ApiError extends Error {
	override name = 'ApiError';

	constructor(
		readonly status: number,
		readonly code: string,
		message: string,
		readonly fields: Record<string, string> = {},
		readonly requestId: string | null = null,
		readonly retryAfterSeconds: number | null = null
	) {
		super(message);
	}

	/** Hanya sesi yang berakhir memicu login ulang; password salah dan 403 tidak. */
	get isSessionExpired(): boolean {
		return this.status === 401 && this.code !== 'INVALID_CREDENTIALS';
	}
}

export async function toApiError(response: Response): Promise<ApiError> {
	const requestId = response.headers.get('X-Request-ID');
	// `|| null` juga membuang NaN dari Retry-After berbentuk tanggal.
	const retryAfter = Number(response.headers.get('Retry-After')) || null;
	const body = (await response.json().catch(() => null)) as { error?: Partial<ErrorBody> } | null;
	const error = body?.error;
	if (typeof error?.code !== 'string' || typeof error.message !== 'string') {
		// Misalnya halaman HTML dari proxy; isinya tidak ditampilkan ke pengguna.
		return unexpectedResponse(response.status, requestId, retryAfter);
	}
	return new ApiError(
		response.status,
		error.code,
		error.message,
		error.fields ?? {},
		error.request_id ?? requestId,
		retryAfter
	);
}

export function unexpectedResponse(
	status: number,
	requestId: string | null = null,
	retryAfter: number | null = null
): ApiError {
	return new ApiError(
		status,
		'UNEXPECTED_RESPONSE',
		'Layanan memberikan respons yang tidak dikenali. Coba lagi.',
		{},
		requestId,
		retryAfter
	);
}
