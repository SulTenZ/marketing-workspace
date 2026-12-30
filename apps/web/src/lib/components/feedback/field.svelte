<script lang="ts">
	import type { HTMLInputAttributes } from 'svelte/elements';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';

	let {
		label,
		hint,
		error,
		value = $bindable(''),
		type = 'text',
		...rest
	}: Omit<HTMLInputAttributes, 'type' | 'files' | 'value'> & {
		label: string;
		hint?: string;
		error?: string;
		value?: string;
		type?: 'text' | 'password' | 'email' | 'time' | 'date' | 'url' | 'search';
	} = $props();
	const id = $props.id();
</script>

<div class="grid gap-2">
	<Label for={id}>{label}</Label>
	<Input
		{id}
		{type}
		bind:value
		aria-invalid={error ? true : undefined}
		aria-describedby={error || hint ? `${id}-note` : undefined}
		{...rest}
	/>
	{#if error}
		<p id="{id}-note" class="text-sm text-destructive">{error}</p>
	{:else if hint}
		<p id="{id}-note" class="text-sm text-muted-foreground">{hint}</p>
	{/if}
</div>
