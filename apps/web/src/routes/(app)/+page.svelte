<script lang="ts">
	import { resolve } from '$app/paths';
	import { Button } from '#lib/components/ui/button/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';

	const session = getSession();
</script>

<h1 class="text-2xl font-semibold tracking-tight">Halo, {session.user?.display_name}</h1>
<p class="mt-2 text-muted-foreground">Anda sudah masuk ke ruang kerja Marketing Unggulmart.</p>
<div class="mt-6 flex flex-wrap gap-3">
	<Button variant="outline" href={resolve('/(app)/settings/profile')}>Lihat profil</Button>
	{#if session.user?.role === 'supervisor'}
		<Button variant="outline" href={resolve('/(app)/settings/users')}>Kelola pengguna</Button>
	{/if}
</div>
