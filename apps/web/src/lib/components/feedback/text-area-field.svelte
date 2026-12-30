<script lang="ts">
	import type { HTMLTextareaAttributes } from 'svelte/elements';
	import { Label } from '#lib/components/ui/label/index.js';

	let {
		label,
		hint,
		error,
		value = $bindable(''),
		...rest
	}: Omit<HTMLTextareaAttributes, 'value'> & {
		label: string;
		hint?: string;
		error?: string;
		value?: string;
	} = $props();
	const id = $props.id();
</script>

<div class="grid gap-2">
	<Label for={id}>{label}</Label>
	<textarea
		{id}
		bind:value
		rows="4"
		class="field-sizing-content max-h-80 min-h-20 w-full min-w-0 rounded-md border border-input bg-transparent px-2.5 py-2 text-base shadow-xs outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20 md:text-sm"
		aria-invalid={error ? true : undefined}
		aria-describedby={error || hint ? `${id}-note` : undefined}
		{...rest}></textarea>
	{#if error || hint}
		<p id="{id}-note" class="text-sm {error ? 'text-destructive' : 'text-muted-foreground'}">
			{error ?? hint}
		</p>
	{/if}
</div>
