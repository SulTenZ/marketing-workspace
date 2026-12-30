<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import {
		transitionLabel,
		type TaskRunner,
		type TaskSummary,
		type Transition
	} from './tasks.svelte.js';

	let {
		task,
		runner,
		compact = false
	}: { task: TaskSummary; runner: TaskRunner; compact?: boolean } = $props();

	const order: Transition[] = ['complete', 'start', 'return_to_todo', 'restore', 'archive'];
	const actions = $derived(
		order.filter(
			(action) => task.allowed_actions.includes(action) && !(compact && action === 'archive')
		)
	);
</script>

{#each actions as action (action)}
	<Button
		size={compact ? 'sm' : 'default'}
		variant={action === 'complete' || action === 'start' ? 'default' : 'outline'}
		disabled={runner.form.pending}
		aria-label={compact ? `${transitionLabel[action]}: ${task.title}` : undefined}
		onclick={() => runner.begin(task, action)}
	>
		{compact && action === 'return_to_todo' ? 'Kembalikan' : transitionLabel[action]}
	</Button>
{/each}
