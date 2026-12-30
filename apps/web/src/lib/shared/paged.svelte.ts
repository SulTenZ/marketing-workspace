import { ApiError } from '#lib/api/errors.js';

type PageResponse<T> = { data: T[]; page: { next_cursor: string | null; has_more: boolean } };

/** Daftar ber-cursor. Respons dari pemuatan yang sudah digantikan diabaikan. */
export class PagedList<T> {
	items = $state.raw<T[]>([]);
	status = $state<'loading' | 'ready' | 'failed'>('loading');
	loadingMore = $state(false);
	cursor = $state<string | null>(null);
	#generation = 0;

	constructor(private fetchPage: (cursor?: string) => Promise<PageResponse<T>>) {}

	async reload() {
		await this.#run(++this.#generation);
	}

	async more() {
		if (!this.cursor || this.loadingMore) return;
		this.loadingMore = true;
		await this.#run(this.#generation, this.cursor);
		this.loadingMore = false;
	}

	async #run(generation: number, cursor?: string) {
		try {
			const result = await this.fetchPage(cursor);
			if (generation !== this.#generation) return;
			this.items = cursor ? [...this.items, ...result.data] : result.data;
			this.cursor = result.page.next_cursor;
			this.status = 'ready';
		} catch (error) {
			if (!(error instanceof ApiError)) throw error;
			if (generation === this.#generation) this.status = 'failed';
		}
	}
}
