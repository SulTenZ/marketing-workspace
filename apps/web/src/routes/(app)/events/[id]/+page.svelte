<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import { Button } from '#lib/components/ui/button/index.js';
	import EventDetail from '#lib/features/events/event-detail.svelte';

	// Bulan dan filter terakhir dipertahankan saat kembali.
	let query = $state('');
	afterNavigate(({ from }) => {
		if (from?.route.id === '/(app)/calendar') query = from.url.search;
	});
</script>

<svelte:head><title>Detail event · Unggulmart Marketing Workspace</title></svelte:head>

<Button
	variant="link"
	class="mb-4 px-0"
	href={query ? resolve(`/(app)/calendar${query as `?${string}`}`) : resolve('/(app)/calendar')}
	>← Kalender</Button
>
{#key page.params.id}<EventDetail id={page.params.id!} />{/key}
