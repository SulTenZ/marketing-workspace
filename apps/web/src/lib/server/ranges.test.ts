import { describe, expect, it } from 'vitest';
import { PART, stitch } from './ranges';

const size = PART * 2 + 100;
const content = Uint8Array.from({ length: size }, (_, i) => i % 251);
function source() {
	const calls: [number, number][] = [];
	const load = async (from: number, to: number) => {
		calls.push([from, to]);
		if (from >= size)
			return new Response('{"error":{}}', {
				status: 416,
				headers: { 'content-range': `bytes */${size}` }
			});
		const last = Math.min(to, size - 1);
		return new Response(content.slice(from, last + 1), {
			status: 206,
			headers: {
				'content-range': `bytes ${from}-${last}/${size}`,
				'content-type': 'video/mp4',
				'content-disposition': 'inline',
				'cache-control': 'private, no-store'
			}
		});
	};
	return { calls, load };
}
/** Membandingkan byte tanpa diff per elemen, yang lambat untuk isi 8 MB. */
const same = async (response: Response, from: number, to: number) =>
	Buffer.from(await response.arrayBuffer()).equals(content.subarray(from, to + 1));

describe('stitch', () => {
	it('tanpa Range mengirim seluruh isi', async () => {
		const response = await stitch(source().load, null);
		expect(response.status).toBe(200);
		expect(response.headers.get('content-length')).toBe(String(size));
		expect(response.headers.get('content-range')).toBeNull();
		expect(response.headers.get('accept-ranges')).toBe('bytes');
		expect(response.headers.get('content-type')).toBe('video/mp4');
		expect(response.headers.get('content-disposition')).toBe('inline');
		expect(await same(response, 0, size - 1)).toBe(true);
	});

	it.each([
		['bytes=0-', 0, size - 1],
		['bytes=100-', 100, size - 1],
		['bytes=0-1', 0, 1],
		[`bytes=${PART - 1}-${PART + 1}`, PART - 1, PART + 1],
		[`bytes=5-${size * 2}`, 5, size - 1]
	])('%s', async (range, from, to) => {
		const response = await stitch(source().load, range);
		expect(response.status).toBe(206);
		expect(response.headers.get('content-range')).toBe(`bytes ${from}-${to}/${size}`);
		expect(response.headers.get('content-length')).toBe(String(to - from + 1));
		expect(await same(response, from, to)).toBe(true);
	});

	it.each(['bytes=9-1', 'bytes=-5', 'bytes=0-1,3-4', 'item=0-1', `bytes=${size}-`])(
		'menolak %s',
		async (range) => {
			expect((await stitch(source().load, range)).status).toBe(416);
		}
	);

	it('membaca potongan di depan sampai habis meski browser lambat', async () => {
		const { load } = source();
		const read: number[] = [];
		const response = await stitch(async (from, to) => {
			const part = await load(from, to);
			return new Proxy(part, {
				get(target, key) {
					if (key === 'arrayBuffer') read.push(from);
					const value = Reflect.get(target, key, target);
					return typeof value === 'function' ? value.bind(target) : value;
				}
			});
		}, null);
		const reader = response.body!.getReader();
		await reader.read();
		await new Promise((resolve) => setTimeout(resolve, 20));
		expect(read).toEqual([0, PART]);
	});

	it('menandai isi agar unduhan yang terputus dapat dilanjutkan', async () => {
		const tag = '"file-1"';
		const status = async (ifRange: string | null) =>
			(await stitch(source().load, 'bytes=100-', tag, ifRange)).status;
		const whole = await stitch(source().load, null, tag);
		expect(whole.headers.get('etag')).toBe(tag);
		expect(await status(null)).toBe(206);
		expect(await status(tag)).toBe(206);
		expect(await status('"lain"')).toBe(200);
	});

	it('meneruskan penolakan server apa adanya', async () => {
		const response = await stitch(
			async () => new Response('{"error":{}}', { status: 401 }),
			'bytes=0-'
		);
		expect(response.status).toBe(401);
		expect(await response.text()).toBe('{"error":{}}');
	});

	it('berhenti mengambil potongan setelah browser memutus', async () => {
		const { calls, load } = source();
		const reader = (await stitch(load, null)).body!.getReader();
		await reader.read();
		await reader.cancel();
		await new Promise((resolve) => setTimeout(resolve, 20));
		expect(calls.length).toBeLessThanOrEqual(2);
	});

	it('memutus respons bila potongan berikutnya gagal, bukan mengirim isi terpotong', async () => {
		const { load } = source();
		const response = await stitch(
			async (from, to) => (from ? new Response(null, { status: 503 }) : load(from, to)),
			null
		);
		await expect(response.arrayBuffer()).rejects.toThrow();
	});
});
