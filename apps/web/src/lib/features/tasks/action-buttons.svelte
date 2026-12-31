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
		compact = false,
		busy = false
	}: {
		task: TaskSummary;
		runner: TaskRunner;
		compact?: boolean;
		/** Perubahan lain pada tugas ini masih dikirim; versinya akan berganti. */
		busy?: boolean;
	} = $props();

	const order: Transition[] = [
		'complete',
		'approve',
		'start',
		'request_review',
		'request_changes',
		'return_to_todo',
		'cancel_review',
		'reopen',
		'restore',
		'archive'
	];
	const actions = $derived(
		order.filter(
			(action) =>
				task.allowed_actions.includes(action) &&
				!(compact && (action === 'archive' || action === 'reopen'))
		)
	);
</script>

{#each actions as action (action)}
	<Button
		size={compact ? 'sm' : 'default'}
		variant={action === actions[0] && order.indexOf(action) < 4 ? 'default' : 'outline'}
		disabled={runner.form.pending || busy}
		aria-label={compact ? `${transitionLabel[action]}: ${task.title}` : undefined}
		onclick={() => runner.begin(task, action)}
	>
		{compact && action === 'return_to_todo' ? 'Kembalikan' : transitionLabel[action]}
	</Button>
{/each}
