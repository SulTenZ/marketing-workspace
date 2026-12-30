<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import AppShell from '#lib/components/layout/app-shell.svelte';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
	const session = getSession();

	// Hanya kenyamanan navigasi; backend tetap memeriksa setiap permintaan.
	$effect(() => {
		if (!session.user) {
			const back = encodeURIComponent(page.url.pathname + page.url.search);
			void goto(session.signedOut ? resolve('/login') : resolve(`/login?next=${back}`), {
				replaceState: true
			});
		} else if (session.user.must_change_password) {
			void goto(resolve('/change-password'), { replaceState: true });
		}
	});
</script>

{#if session.user && !session.user.must_change_password}
	<!-- Akun berbeda dari tab lain tidak boleh mewarisi data halaman lama. -->
	{#key session.user.id}
		<AppShell user={session.user}>{@render children()}</AppShell>
	{/key}
{/if}
