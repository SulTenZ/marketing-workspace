<script lang="ts">
	import './layout.css';
	import LoadError from '#lib/components/feedback/load-error.svelte';
	import { Toaster } from '#lib/components/ui/sonner/index.js';
	import { Session, setSession } from '#lib/features/auth/session.svelte.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
	const session = setSession(new Session());
	void session.load();
</script>

<svelte:head>
	<title>Unggulmart Marketing Workspace</title>
</svelte:head>

<svelte:document
	onvisibilitychange={() => {
		if (document.visibilityState === 'visible') void session.load();
	}}
/>

{#if session.status === 'loading'}
	<p role="status" class="p-8 text-center text-sm text-muted-foreground">Memuat…</p>
{:else if session.status === 'failed'}
	<main class="mx-auto max-w-md p-8">
		<LoadError message="Aplikasi tidak dapat terhubung ke layanan." retry={() => session.load()} />
	</main>
{:else}
	{@render children()}
{/if}
<Toaster position="top-center" />
