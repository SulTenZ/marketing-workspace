const INTERVAL = 60_000;

/** Menyegarkan tiap 60 detik dan saat kembali ke tab, hanya selama tab terlihat dan online. */
export function poll(refresh: () => void): () => void {
	const tick = () => {
		if (document.visibilityState === 'visible' && navigator.onLine) refresh();
	};
	const timer = setInterval(tick, INTERVAL);
	document.addEventListener('visibilitychange', tick);
	window.addEventListener('online', tick);
	return () => {
		clearInterval(timer);
		document.removeEventListener('visibilitychange', tick);
		window.removeEventListener('online', tick);
	};
}
