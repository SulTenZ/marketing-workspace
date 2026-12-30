/** Hanya menerima path relatif di origin yang sama; selain itu kembali ke beranda. */
export function safeNext(value: string | null, origin: string): string {
	if (!value?.startsWith('/')) return '/';
	let url: URL;
	try {
		url = new URL(value, origin);
	} catch {
		return '/';
	}
	if (url.origin !== origin || ['/login', '/change-password'].includes(url.pathname)) return '/';
	const path = url.pathname + url.search + url.hash;
	// Normalisasi URL dapat menghasilkan `//host`, yang berarti situs lain.
	return path.startsWith('//') ? '/' : path;
}
