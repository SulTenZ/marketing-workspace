<script lang="ts">
	import { resolve } from '$app/paths';
	import ActionButtons from './action-buttons.svelte';
	import { deadlineLabel } from './deadline.js';
	import TaskBadges from './task-badges.svelte';
	import type { TaskRunner, TaskSummary } from './tasks.svelte.js';

	let {
		task,
		runner,
		status = true
	}: { task: TaskSummary; runner: TaskRunner; status?: boolean } = $props();
</script>

<div class="flex flex-wrap items-center justify-between gap-3">
	<div class="grid min-w-0 gap-1.5">
		<p class="wrap-anywhere">
			<span class="text-sm text-muted-foreground">TASK-{task.number}</span>
			<a
				href={resolve('/(app)/tasks/[id]', { id: task.id })}
				draggable="false"
				class="rounded-sm font-medium underline-offset-4 outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring"
				>{task.title}</a
			>
		</p>
		<p class="flex flex-wrap items-center gap-2"><TaskBadges {task} {status} /></p>
		<p class="text-sm wrap-anywhere text-muted-foreground">
			{task.assignee.display_name} · {deadlineLabel(task)}{task.checklist.total
				? ` · Checklist ${task.checklist.done}/${task.checklist.total}`
				: ''}
		</p>
	</div>
	<div class="flex flex-wrap gap-2 empty:hidden"><ActionButtons {task} {runner} compact /></div>
</div>
