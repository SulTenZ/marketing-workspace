<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';

	let {
		label,
		options,
		value,
		onselect
	}: {
		label: string;
		options: { value: string; label: string }[];
		value: string;
		onselect: (value: string) => void;
	} = $props();
</script>

<div role="group" aria-label={label} class="flex w-fit gap-1 rounded-lg border p-1">
	{#each options as option (option.value)}
		<Button
			size="sm"
			variant={option.value === value ? 'default' : 'ghost'}
			aria-pressed={option.value === value}
			onclick={() => onselect(option.value)}>{option.label}</Button
		>
	{/each}
</div>
