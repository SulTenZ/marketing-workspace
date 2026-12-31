/** Batas satu potongan API; Vercel membatasi body respons 4,5 MB. */
export const PART = 4 * 1024 * 1024;

/**
 * Menyambung potongan API menjadi satu respons yang dapat diputar dan digeser browser.
 * Satu potongan diambil di depan agar video tidak menunggu setiap pengambilan.
 * etag membuat browser dapat melanjutkan unduhan yang terputus oleh batas waktu fungsi.
 */
export async function stitch(
	load: (from: number, to: number) => Promise<Response>,
	range: string | null,
	etag = '',
	ifRange: string | null = null
): Promise<Response> {
	if (ifRange !== null && ifRange !== etag) range = null;
	const asked = range === null ? ['', '0', ''] : /^bytes=(\d+)-(\d*)$/.exec(range);
	const from = Number(asked?.[1]);
	const until = asked?.[2] ? Number(asked[2]) : Infinity;
	if (!asked || !Number.isSafeInteger(from) || until < from)
		return new Response(null, { status: 416 });

	const part = (start: number, last: number) => load(start, Math.min(last, start + PART - 1));
	const first = await part(from, until);
	if (first.status !== 206) return first;
	const size = Number(first.headers.get('content-range')?.split('/')[1]);
	const last = Math.min(until, size - 1);

	let next = from;
	// Dibaca sampai habis saat diminta, agar batas waktu proxy tidak bergantung pada kecepatan browser.
	const read = async (response: Response) => {
		if (response.status !== 206) throw new Error(`potongan gagal: ${response.status}`);
		return new Uint8Array(await response.arrayBuffer());
	};
	let ready: Promise<Uint8Array<ArrayBuffer>> | null = read(first);
	ready.catch(() => {});
	const body = new ReadableStream<Uint8Array>(
		{
			async pull(controller) {
				const data = await ready!;
				if (!data.length) throw new Error('potongan kosong');
				next += data.length;
				ready = next <= last ? part(next, last).then(read) : null;
				// Kegagalan dilaporkan saat potongan itu dibaca.
				ready?.catch(() => {});
				controller.enqueue(data);
				if (!ready) controller.close();
			}
		},
		{ highWaterMark: 0 }
	);
	const headers = new Headers(first.headers);
	headers.set('accept-ranges', 'bytes');
	if (etag) headers.set('etag', etag);
	headers.set('content-length', String(last - from + 1));
	if (range === null) headers.delete('content-range');
	else headers.set('content-range', `bytes ${from}-${last}/${size}`);
	return new Response(body, { status: range === null ? 200 : 206, headers });
}
