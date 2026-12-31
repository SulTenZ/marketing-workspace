<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import { ApiError } from '#lib/api/errors.js';
	import type { components } from '#lib/api/generated/schema.js';
	import LoadError from '#lib/components/feedback/load-error.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { activityLabel } from '#lib/features/tasks/activity.js';
	import EventDialog from '#lib/features/events/event-dialog.svelte';
	import { categoryLabel } from '#lib/features/events/events.js';
	import { scheduleLabel } from '#lib/features/events/schedule.js';
	import ScopeToggle from '#lib/features/tasks/scope-toggle.svelte';
	import TaskDialog from '#lib/features/tasks/task-dialog.svelte';
	import { kindLabel, type TaskSummary } from '#lib/features/tasks/tasks.svelte.js';
	import { formatInstant } from '#lib/shared/format.js';
	import { poll } from '#lib/shared/poll.js';

	type Dashboard =
		components['responses']['DashboardResult']['content']['application/json']['data'];
	const session = getSession();
	let scope = $state<'mine' | 'team'>('mine');
	let data = $state.raw<Dashboard | null>(null);
	let reviewing = $state.raw<TaskSummary[]>([]);
	let failed = $state(false);
	let creating = $state<'task' | 'event' | null>(null);
	const cards = [
		{ key: 'todo', label: 'Belum Dimulai', query: 'status=todo' },
		{ key: 'in_progress', label: 'Dikerjakan', query: 'status=in_progress' },
		{ key: 'review', label: 'Menunggu Review', query: 'status=review' },
		{ key: 'done', label: 'Selesai', query: 'status=done' },
		{ key: 'overdue', label: 'Terlambat', query: 'overdue=true' }
	] as const;

	async function load() {
		const wanted = scope;
		try {
			const [result, waiting] = await Promise.all([
				session.api.GET('/dashboard', { params: { query: { scope: wanted } } }),
				session.api.GET('/tasks', { params: { query: { reviewing: true, limit: 100 } } })
			]);
			if (wanted !== scope) return;
			data = result.data!.data;
			reviewing = waiting.data!.data;
			failed = false;
		} catch (error) {
			if (!(error instanceof ApiError)) throw error;
			if (wanted === scope) failed = true;
		}
	}
	void load();
	onMount(() => poll(load));
</script>

<div class="flex flex-wrap items-center justify-between gap-3">
	<h1 class="text-2xl font-semibold tracking-tight wrap-anywhere">
		Halo, {session.user?.display_name}
	</h1>
	<div class="flex flex-wrap gap-2">
		<Button variant="outline" onclick={() => (creating = 'event')}>Tambah event</Button>
		<Button onclick={() => (creating = 'task')}>Tambah tugas</Button>
	</div>
</div>
<div class="mt-6 grid grid-cols-[minmax(0,1fr)] gap-8">
	{#if reviewing.length}
		<section class="grid gap-3" aria-labelledby="judul-review">
			<h2 id="judul-review" class="text-lg font-medium">Perlu dicek</h2>
			<ul class="divide-y rounded-lg border text-sm">
				{#each reviewing as task (task.id)}
					<li class="p-3 wrap-anywhere">
						<a
							href={resolve('/(app)/tasks/[id]', { id: task.id })}
							class="rounded-sm font-medium underline underline-offset-4 outline-none focus-visible:ring-3 focus-visible:ring-ring"
							>TASK-{task.number} {task.title}</a
						>
						<span class="block text-muted-foreground"
							>{kindLabel[task.kind]} dari {task.assignee.display_name}</span
						>
					</li>
				{/each}
			</ul>
		</section>
	{/if}
	<section class="grid gap-4" aria-label="Ringkasan tugas">
		<ScopeToggle
			label="Cakupan"
			value={scope}
			options={[
				{ value: 'mine', label: 'Tugas Saya' },
				{ value: 'team', label: 'Semua Tugas' }
			]}
			onselect={(value) => {
				scope = value === 'team' ? 'team' : 'mine';
				data = null;
				void load();
			}}
		/>
		{#if data}
			<ul class="grid grid-cols-2 gap-3 lg:grid-cols-5">
				{#each cards as card (card.key)}
					<li>
						<a
							href={resolve(`/(app)/tasks?${card.query}${scope === 'team' ? '&scope=team' : ''}`)}
							class="grid gap-1 rounded-lg border p-4 outline-none hover:bg-accent focus-visible:ring-3 focus-visible:ring-ring"
						>
							<span class="text-sm text-muted-foreground">{card.label}</span>
							<span class="text-2xl font-semibold tabular-nums">{data.counts[card.key]}</span>
						</a>
					</li>
				{/each}
			</ul>
			<p class="text-sm text-muted-foreground">
				Tugas terlambat juga terhitung pada statusnya masing-masing.
			</p>
		{:else if !failed}
			<Skeleton class="h-24" />
		{/if}
		{#if failed && !data}<LoadError retry={load} />{/if}
	</section>

	{#if data}
		<section class="grid gap-3" aria-labelledby="judul-event">
			<h2 id="judul-event" class="text-lg font-medium">Event terdekat</h2>
			{#if data.events.length}
				<ul class="divide-y rounded-lg border text-sm">
					{#each data.events as event (event.id)}
						<li class="p-3 wrap-anywhere">
							<a
								href={resolve('/(app)/events/[id]', { id: event.id })}
								class="rounded-sm font-medium underline underline-offset-4 outline-none focus-visible:ring-3 focus-visible:ring-ring"
								>{event.title}</a
							>
							{#if event.is_ongoing}<Badge class="ml-1">Sedang berlangsung</Badge>{/if}
							<span class="block text-muted-foreground"
								>{categoryLabel[event.category]} · {scheduleLabel(event)}</span
							>
						</li>
					{/each}
				</ul>
			{:else}
				<p class="rounded-lg border p-8 text-center text-sm text-muted-foreground">
					Tidak ada event dalam 30 hari ke depan.
				</p>
			{/if}
		</section>
		<section class="grid gap-3" aria-labelledby="judul-aktivitas">
			<h2 id="judul-aktivitas" class="text-lg font-medium">Aktivitas tim terbaru</h2>
			{#if data.activities.length}
				<ol class="divide-y rounded-lg border text-sm">
					{#each data.activities as item (item.id)}
						<li class="p-3 wrap-anywhere">
							<span class="font-medium">{item.actor.display_name}</span>
							{activityLabel[item.action] ?? item.action} ·
							<a
								href={resolve('/(app)/tasks/[id]', { id: item.task.id })}
								class="rounded-sm underline underline-offset-4 outline-none focus-visible:ring-3 focus-visible:ring-ring"
								>TASK-{item.task.number} {item.task.title}</a
							>
							<span class="block text-muted-foreground">{formatInstant(item.created_at)}</span>
						</li>
					{/each}
				</ol>
			{:else}
				<p class="rounded-lg border p-8 text-center text-sm text-muted-foreground">
					Belum ada aktivitas. Mulai dengan menambah tugas.
				</p>
			{/if}
		</section>
	{/if}
</div>

{#if creating === 'task'}
	<TaskDialog
		task={null}
		onclose={() => (creating = null)}
		onsaved={() => {
			creating = null;
			void load();
		}}
	/>
{:else if creating}
	<EventDialog
		event={null}
		onclose={() => (creating = null)}
		onsaved={() => {
			creating = null;
			void load();
		}}
	/>
{/if}
