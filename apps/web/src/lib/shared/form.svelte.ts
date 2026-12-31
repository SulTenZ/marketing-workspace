import { ApiError } from '#lib/api/errors.js';

/** State satu form. Key idempotency bertahan saat payload yang sama dicoba lagi. */
export class FormState {
	pending = $state(false);
	error = $state.raw<ApiError | null>(null);
	#payload: string | undefined;
	#key = '';

	/** Pesan umum; error per field ditampilkan di field-nya. */
	get message(): string | null {
		if (!this.error) return null;
		const wait = this.error.retryAfterSeconds;
		return wait
			? `Terlalu banyak percobaan. Coba lagi dalam ${Math.ceil(wait / 60)} menit.`
			: this.error.message;
	}

	async submit(payload: unknown, action: (key: string) => Promise<unknown>): Promise<boolean> {
		if (this.pending) return false;
		const serialized = JSON.stringify(payload);
		if (serialized !== this.#payload) {
			this.#payload = serialized;
			this.#key = crypto.randomUUID();
		}
		this.pending = true;
		this.error = null;
		try {
			await action(this.#key);
			this.#payload = undefined;
			return true;
		} catch (error) {
			if (!(error instanceof ApiError)) throw error;
			this.error = error;
			return false;
		} finally {
			this.pending = false;
		}
	}
}

/** Menerapkan data terbaru pada isian yang belum disentuh; mengembalikan nilai server yang bentrok. */
export function mergeDraft<T extends Record<string, unknown>>(draft: T, old: T, next: T) {
	const conflicts: Partial<T> = {};
	for (const name of Object.keys(next) as (keyof T)[]) {
		if (draft[name] === old[name]) draft[name] = next[name];
		else if (next[name] !== old[name] && next[name] !== draft[name]) conflicts[name] = next[name];
	}
	return conflicts;
}
