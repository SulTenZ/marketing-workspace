<script lang="ts">
	import type { Snippet } from 'svelte';

	let { title, description, children }: { title: string; description: string; children: Snippet } =
		$props();
</script>

<main class="mx-auto grid min-h-dvh max-w-sm content-center gap-6 px-4 py-12">
	<header class="grid gap-1">
		<p class="text-sm text-muted-foreground">Unggulmart Marketing Workspace</p>
		<h1 class="text-2xl font-semibold tracking-tight">{title}</h1>
		<p class="text-sm text-muted-foreground">{description}</p>
	</header>
	{@render children()}
</main>
