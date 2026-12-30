import { createContext } from 'svelte';
import { createApiClient } from '#lib/api/client.js';
import { ApiError } from '#lib/api/errors.js';
import type { components } from '#lib/api/generated/schema.js';

export type SessionUser = components['schemas']['Session']['user'];

/** Identitas dan client API satu tab. Dibuat di layout root, bukan sebagai variabel modul. */
export class Session {
	user = $state.raw<SessionUser | null>(null);
	status = $state<'loading' | 'ready' | 'failed'>('loading');
	/** Logout yang disengaja tidak perlu kembali ke halaman terakhir. */
	signedOut = false;

	api = createApiClient({ onSessionExpired: () => (this.user = null) });

	/** Juga menyegarkan token CSRF bila tab lain masuk ulang. */
	async load() {
		try {
			const { data } = await this.api.GET('/auth/me');
			this.user = data!.data.user;
			this.status = 'ready';
		} catch (error) {
			if (!(error instanceof ApiError)) throw error;
			if (error.isSessionExpired) this.status = 'ready';
			// Gangguan sesaat tidak membuang halaman yang sudah terbuka.
			else if (this.status !== 'ready') this.status = 'failed';
		}
	}

	async login(identifier: string, password: string) {
		const { data } = await this.api.POST('/auth/login', { body: { identifier, password } });
		this.signedOut = false;
		this.user = data!.data.user;
	}

	async changePassword(current_password: string, new_password: string) {
		const { data } = await this.api.POST('/auth/change-password', {
			body: { current_password, new_password }
		});
		this.user = data!.data.user;
	}

	async logout() {
		try {
			await this.api.POST('/auth/logout');
		} catch (error) {
			if (!(error instanceof ApiError) || !error.isSessionExpired) throw error;
		}
		this.signedOut = true;
		this.user = null;
	}
}

export const [getSession, setSession] = createContext<Session>();
