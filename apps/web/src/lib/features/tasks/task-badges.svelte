<script lang="ts">
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { kindLabel, priorityLabel, statusLabel, type TaskSummary } from './tasks.svelte.js';

	let { task, status = true }: { task: TaskSummary; status?: boolean } = $props();
</script>

{#if status}<Badge variant="secondary">{statusLabel[task.status]}</Badge>{/if}
<Badge variant="outline">{kindLabel[task.kind]}</Badge>
<Badge variant="outline">Prioritas {priorityLabel[task.priority]}</Badge>
{#if task.is_overdue}<Badge variant="destructive">Terlambat</Badge>{/if}
{#if task.archived_at}<Badge variant="outline">Arsip</Badge>{/if}
