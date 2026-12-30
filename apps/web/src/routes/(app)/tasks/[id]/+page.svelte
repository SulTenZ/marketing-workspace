<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import { Button } from '#lib/components/ui/button/index.js';
	import TaskDetail from '#lib/features/tasks/task-detail.svelte';

	// Filter daftar terakhir dipertahankan saat kembali.
	let query = $state('');
	afterNavigate(({ from }) => {
		if (from?.route.id === '/(app)/tasks') query = from.url.search;
	});
</script>

<svelte:head><title>Detail tugas · Unggulmart Marketing Workspace</title></svelte:head>

<Button
	variant="link"
	class="mb-4 px-0"
	href={query ? resolve(`/(app)/tasks${query as `?${string}`}`) : resolve('/(app)/tasks')}
	>← Semua tugas</Button
>
{#key page.params.id}<TaskDetail id={page.params.id!} />{/key}
