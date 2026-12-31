import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { CHUNK, uploadFile } from './upload';

const size = CHUNK * 2 + 10;
const file = () => new File([new Uint8Array(size)], 'a.mp4');
const signal = () => new AbortController().signal;
/** Sesi tiruan: kirim() menentukan jawaban tiap PUT berdasarkan Content-Range. */
function session(reply: (range: string, call: number) => Response | Error) {
	const ranges: string[] = [];
	const send = (async (_url, init) => {
		const range = new Headers(init!.headers).get('content-range')!;
		ranges.push(range);
		const answer = reply(range, ranges.length);
		if (answer instanceof Error) throw answer;
		return answer;
	}) as typeof fetch;
	return { ranges, send };
}
const more = (last?: number) =>
	new Response(null, {
		status: 308,
		headers: last === undefined ? {} : { range: `bytes=0-${last}` }
	});

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

describe('uploadFile', () => {
	it('melanjutkan dari posisi yang diterima server dan melaporkan kemajuan', async () => {
		// Server hanya menyimpan separuh potongan pertama.
		const { ranges, send } = session((_, call) =>
			call === 1 ? more(CHUNK / 2 - 1) : call === 2 ? more(CHUNK * 1.5 - 1) : new Response('{}')
		);
		const progress: number[] = [];
		await uploadFile(file(), 'https://up.test/s', (ratio) => progress.push(ratio), signal(), send);
		expect(ranges).toEqual([
			`bytes 0-${CHUNK - 1}/${size}`,
			`bytes ${CHUNK / 2}-${CHUNK * 1.5 - 1}/${size}`,
			`bytes ${CHUNK * 1.5}-${size - 1}/${size}`
		]);
		expect(progress.at(-1)).toBe(1);
		expect(progress).toEqual([...progress].sort((a, b) => a - b));
	});

	it('menanyakan posisi setelah jaringan putus atau server gagal', async () => {
		const { ranges, send } = session((range, call) => {
			if (call === 2) return new TypeError('Failed to fetch');
			if (call === 3) return new Response(null, { status: 503 });
			if (range.startsWith('bytes */')) return more(CHUNK - 1);
			return call === 1
				? more(CHUNK - 1)
				: range.startsWith(`bytes ${CHUNK}-`)
					? more(CHUNK * 2 - 1)
					: new Response('{}');
		});
		const done = uploadFile(file(), 'https://up.test/s', () => {}, signal(), send);
		await vi.runAllTimersAsync();
		await done;
		expect(ranges.slice(2)).toEqual([
			`bytes */${size}`,
			`bytes */${size}`,
			`bytes ${CHUNK}-${CHUNK * 2 - 1}/${size}`,
			`bytes ${CHUNK * 2}-${size - 1}/${size}`
		]);
	});

	it('menganggap selesai bila potongan terakhir sampai tetapi jawabannya hilang', async () => {
		const { send } = session((range, call) =>
			range.startsWith('bytes */')
				? new Response('{}')
				: call < 3
					? more(CHUNK * call - 1)
					: new TypeError('putus')
		);
		const done = uploadFile(file(), 'https://up.test/s', () => {}, signal(), send);
		await vi.runAllTimersAsync();
		await expect(done).resolves.toBeUndefined();
	});

	it('menyerah setelah lima kegagalan berturut-turut dengan jeda naik', async () => {
		const { ranges, send } = session(() => new TypeError('Failed to fetch'));
		const started = Date.now();
		const done = uploadFile(file(), 'https://up.test/s', () => {}, signal(), send);
		const failed = expect(done).rejects.toThrow('Koneksi terputus');
		await vi.runAllTimersAsync();
		await failed;
		expect(ranges).toHaveLength(6);
		expect(Date.now() - started).toBe(31_000);
	});

	it('melanjutkan sesi lama dengan menanyakan posisinya dahulu', async () => {
		const { ranges, send } = session((_, call) =>
			call === 1 ? more(CHUNK * 2 - 1) : new Response('{}')
		);
		await uploadFile(file(), 'https://up.test/s', () => {}, signal(), send, true);
		expect(ranges).toEqual([`bytes */${size}`, `bytes ${CHUNK * 2}-${size - 1}/${size}`]);
	});

	it('berhenti saat sesi ditolak, dibatalkan, atau file kosong', async () => {
		const rejected = session(() => new Response(null, { status: 410 }));
		await expect(
			uploadFile(file(), 'https://up.test/s', () => {}, signal(), rejected.send)
		).rejects.toThrow('Unggahan ditolak');
		expect(rejected.ranges).toHaveLength(1);

		const control = new AbortController();
		const cancelled = session(() => {
			control.abort();
			return more(CHUNK - 1);
		});
		await expect(
			uploadFile(file(), 'https://up.test/s', () => {}, control.signal, cancelled.send)
		).rejects.toHaveProperty('name', 'AbortError');
		expect(cancelled.ranges).toHaveLength(1);

		const empty = session(() => new Response('{}'));
		await expect(
			uploadFile(new File([], 'a.mp4'), 'https://up.test/s', () => {}, signal(), empty.send)
		).rejects.toThrow('File kosong');
		expect(empty.ranges).toHaveLength(0);
	});
});
