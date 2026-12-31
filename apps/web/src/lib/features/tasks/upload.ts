export const CHUNK = 8 * 1024 * 1024;
const MAX_RETRIES = 5;

/** Kegagalan unggah dengan pesan yang siap ditampilkan. */
export class UploadError extends Error {
	override name = 'UploadError';
	constructor(
		message: string,
		/** Sesi unggah masih berlaku dan dapat dilanjutkan. */
		readonly resumable = false
	) {
		super(message);
	}
}

/**
 * Mengirim file langsung ke sesi unggah Drive per potongan. Setelah gangguan, posisi
 * ditanyakan ke Drive agar byte yang sudah sampai tidak dikirim ulang.
 */
export async function uploadFile(
	file: File,
	url: string,
	onprogress: (ratio: number) => void,
	signal: AbortSignal,
	send: typeof fetch = fetch,
	/** Sesi pernah berjalan; posisinya ditanyakan dahulu. */
	resume = false
): Promise<void> {
	if (!file.size) throw new UploadError('File kosong.');
	let at = 0;
	let retries = 0;
	let asking = resume;
	while (true) {
		signal.throwIfAborted();
		const end = Math.min(at + CHUNK, file.size);
		let response: Response | null = null;
		try {
			response = await send(url, {
				method: 'PUT',
				signal,
				headers: { 'content-range': `bytes ${asking ? '*' : `${at}-${end - 1}`}/${file.size}` },
				body: asking ? undefined : file.slice(at, end)
			});
		} catch {
			signal.throwIfAborted();
		}
		if (response?.ok) return onprogress(1);
		if (response && response.status >= 400 && response.status < 500 && response.status !== 429) {
			throw new UploadError('Unggahan ditolak penyimpanan. Pilih filenya lagi untuk mengulang.');
		}
		if (response?.status === 308) {
			const next = Number(response.headers.get('range')?.split('-')[1] ?? -1) + 1;
			const moved = next > at;
			if (moved) retries = 0;
			if (moved || asking) {
				at = next;
				asking = false;
				onprogress(at / file.size);
				continue;
			}
		}
		if (retries === MAX_RETRIES) {
			throw new UploadError('Koneksi terputus. Periksa internet, lalu lanjutkan.', true);
		}
		await new Promise((resolve) => setTimeout(resolve, 1000 * 2 ** retries++));
		asking = true;
	}
}
