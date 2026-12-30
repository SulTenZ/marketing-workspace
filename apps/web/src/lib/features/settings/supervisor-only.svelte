<script lang="ts">
	import type { Snippet } from 'svelte';
	import { getSession } from '#lib/features/auth/session.svelte.js';

	let { children }: { children: Snippet } = $props();
	const session = getSession();
</script>

{#if session.user?.role === 'supervisor'}
	{@render children()}
{:else}
	<h1 class="text-2xl font-semibold tracking-tight">Tidak ada akses</h1>
	<p class="mt-2 text-muted-foreground">Halaman ini hanya untuk Supervisor.</p>
{/if}
