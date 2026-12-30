import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { PagedList } from './paged.svelte';
import { poll } from './poll';

beforeEach(() => {
	vi.useFakeTimers();
	vi.stubGlobal('document', Object.assign(new EventTarget(), { visibilityState: 'visible' }));
	vi.stubGlobal('window', new EventTarget());
	vi.stubGlobal('navigator', { onLine: true });
});
afterEach(() => {
	vi.useRealTimers();
	vi.unstubAllGlobals();
});

it('berhenti saat tersembunyi atau offline dan setelah dibersihkan', () => {
	const refresh = vi.fn();
	const stop = poll(refresh);
	vi.advanceTimersByTime(59_999);
	expect(refresh).toHaveBeenCalledTimes(0);
	vi.advanceTimersByTime(1);
	expect(refresh).toHaveBeenCalledTimes(1);

	Object.assign(document, { visibilityState: 'hidden' });
	vi.advanceTimersByTime(180_000);
	expect(refresh).toHaveBeenCalledTimes(1);
	Object.assign(document, { visibilityState: 'visible' });
	document.dispatchEvent(new Event('visibilitychange'));
	expect(refresh).toHaveBeenCalledTimes(2);

	Object.assign(navigator, { onLine: false });
	vi.advanceTimersByTime(60_000);
	expect(refresh).toHaveBeenCalledTimes(2);
	stop();
	Object.assign(navigator, { onLine: true });
	window.dispatchEvent(new Event('online'));
	vi.advanceTimersByTime(60_000);
	expect(refresh).toHaveBeenCalledTimes(2);
});

it('penyegaran mempertahankan halaman yang sudah dibuka', async () => {
	let first = 'a';
	const list = new PagedList<string>(async (cursor) =>
		cursor
			? { data: ['c', 'd'], page: { next_cursor: 'lagi', has_more: true } }
			: { data: [first, 'b'], page: { next_cursor: 'x', has_more: true } }
	);
	await list.reload();
	await list.more();
	first = 'A';
	await list.refresh();
	expect(list.items).toEqual(['A', 'b', 'c', 'd']);
	expect(list.cursor).toBe('lagi');
});
