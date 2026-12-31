<script lang="ts">
	import { resolve } from '$app/paths';
	import FormError from '#lib/components/feedback/form-error.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { FormState } from '#lib/shared/form.svelte.js';
	import { roleLabel } from '#lib/shared/format.js';

	const session = getSession();
	const form = new FormState();
</script>

<svelte:head><title>Profil · Unggulmart Marketing Workspace</title></svelte:head>

<h1 class="text-2xl font-semibold tracking-tight">Profil</h1>
{#if session.user}
	<dl class="mt-6 grid max-w-lg gap-4 rounded-lg border p-6 sm:grid-cols-[8rem_1fr]">
		<dt class="text-sm text-muted-foreground">Nama</dt>
		<dd class="wrap-anywhere">{session.user.display_name}</dd>
		<dt class="text-sm text-muted-foreground">Username</dt>
		<dd class="wrap-anywhere">{session.user.username}</dd>
		<dt class="text-sm text-muted-foreground">Email</dt>
		<dd class="wrap-anywhere">{session.user.email ?? 'Belum diisi'}</dd>
		<dt class="text-sm text-muted-foreground">Peran</dt>
		<dd>{roleLabel[session.user.role]}</dd>
	</dl>
	<p class="mt-3 text-sm text-muted-foreground">Nama, email, dan peran diubah oleh Supervisor.</p>
{/if}
{#if session.user?.role === 'supervisor'}
	<nav aria-label="Administrasi" class="mt-6 flex flex-wrap gap-3 md:hidden">
		<Button variant="outline" href={resolve('/(app)/settings/users')}>Pengguna</Button>
		<Button variant="outline" href={resolve('/(app)/settings/workspace')}>Pengaturan</Button>
	</nav>
{/if}
<div class="mt-6 grid max-w-lg gap-3">
	<FormError message={form.message} />
	<div class="flex flex-wrap gap-3">
		<Button variant="outline" href={resolve('/change-password')}>Ganti password</Button>
		<Button
			variant="outline"
			disabled={form.pending}
			onclick={() => form.submit(null, () => session.logout())}>Keluar</Button
		>
	</div>
</div>
