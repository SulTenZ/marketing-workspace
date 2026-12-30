import { defineEnvVars } from '@sveltejs/kit/env';

export const variables = defineEnvVars({
	API_ORIGIN: {
		description: 'Origin backend Go; hanya dibaca server.',
		// Tidak melempar saat kosong karena build ikut membaca env; proxy menjawab 503.
		schema: (value) => {
			if (!value) return undefined;
			const url = new URL(value);
			const local = ['127.0.0.1', 'localhost'].includes(url.hostname);
			if (url.origin !== value || (url.protocol !== 'https:' && !local)) {
				throw new Error('API_ORIGIN harus berupa origin HTTPS tanpa path');
			}
			return value;
		}
	},
	PROXY_SECRET: {
		description: 'Sama dengan PROXY_SECRET API; membuktikan IP pengunjung berasal dari web.',
		schema: (value) => value || undefined
	},
	API_BYPASS_SECRET: {
		description: 'Protection Bypass Vercel milik project API; hanya untuk preview.',
		schema: (value) => value || undefined
	}
});
