<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { SvelteURLSearchParams } from 'svelte/reactivity';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import { ApiError } from '#lib/api/errors.js';
	import type { operations } from '#lib/api/generated/schema.js';
	import Field from '#lib/components/feedback/field.svelte';
	import LoadError from '#lib/components/feedback/load-error.svelte';
	import SelectField from '#lib/components/feedback/select-field.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { PagedList } from '#lib/shared/paged.svelte.js';
	import { poll } from '#lib/shared/poll.js';
	import RequestReviewDialog from './request-review-dialog.svelte';
	import ReasonDialog from './reason-dialog.svelte';
	import ScopeToggle from './scope-toggle.svelte';
	import TaskBoard from './task-board.svelte';
	import TaskCard from './task-card.svelte';
	import TaskDialog from './task-dialog.svelte';
	import {
		activePeople,
		kindLabel,
		priorityLabel,
		statusLabel,
		TaskRunner,
		type Person,
		type Status,
		type TaskSummary
	} from './tasks.svelte.js';

	type Query = NonNullable<operations['listTasks']['parameters']['query']>;
	const session = getSession();

	// URL adalah sumber filter, sehingga tampilan dapat dibagikan dan tombol kembali bekerja.
	const param = (name: string) => page.url.searchParams.get(name) ?? '';
	const board = $derived(param('view') === 'board');
	const scope = $derived(param('scope') === 'team' ? 'team' : 'mine');

	const load = (status?: Status) => async (cursor?: string) => {
		const text = param('q').trim();
		const query = {
			scope,
			status: status ?? (param('status') || undefined),
			priority: param('priority') || undefined,
			kind: param('kind') || undefined,
			assignee_id: (scope === 'team' && param('assignee_id')) || undefined,
			overdue: param('overdue') === 'true' || undefined,
			archived: param('archived') === 'true' || undefined,
			q: text.length > 1 ? text : undefined,
			cursor
		} as Query;
		return (await session.api.GET('/tasks', { params: { query } })).data!;
	};
	const list = new PagedList<TaskSummary>(load());
	const columns = (['todo', 'in_progress', 'review', 'done'] as const).map((status) => ({
		status,
		list: new PagedList<TaskSummary>(load(status))
	}));
	const shown = $derived(board ? columns.map((column) => column.list) : [list]);
	const refresh = () => shown.forEach((each) => void each.refresh());

	$effect(() => {
		void page.url.search;
		untrack(() => shown.forEach((each) => void each.reload()));
	});
	onMount(() => poll(refresh));

	const runner = new TaskRunner(session, refresh);
	let creating = $state(false);
	let search = $state(param('q'));
	let people = $state.raw<Person[]>([]);
	activePeople(session).then(
		(active) => (people = active),
		(error) => {
			// Tanpa daftar ini hanya filter penanggung jawab yang tidak tersedia.
			if (!(error instanceof ApiError)) throw error;
		}
	);

	function set(changes: Record<string, string>) {
		const next = new SvelteURLSearchParams(page.url.search);
		for (const [name, value] of Object.entries(changes)) {
			if (value) next.set(name, value);
			else next.delete(name);
		}
		void goto(resolve(`/(app)/tasks?${next}`), {
			replace: true,
			reset: false
		});
	}
	const filtered = $derived(
		['q', 'status', 'priority', 'kind', 'assignee_id', 'overdue', 'archived'].some((name) =>
			param(name)
		)
	);
</script>

{#snippet toggle(name: string, label: string)}
	<label class="flex min-h-9 items-center gap-2 text-sm">
		<input
			type="checkbox"
			class="size-4 accent-primary"
			checked={param(name) === 'true'}
			onchange={(event) => set({ [name]: event.currentTarget.checked ? 'true' : '' })}
		/>
		{label}
	</label>
{/snippet}

<div class="flex flex-wrap items-center justify-between gap-3">
	<h1 class="text-2xl font-semibold tracking-tight">Tugas</h1>
	<Button onclick={() => (creating = true)}>Tambah tugas</Button>
</div>

<div class="mt-6 flex flex-wrap items-center justify-between gap-3">
	<ScopeToggle
		label="Cakupan"
		value={scope}
		options={[
			{ value: 'mine', label: 'Tugas Saya' },
			{ value: 'team', label: 'Semua Tugas' }
		]}
		onselect={(value) => set({ scope: value === 'team' ? value : '', assignee_id: '' })}
	/>
	<ScopeToggle
		label="Tampilan"
		value={board ? 'board' : 'list'}
		options={[
			{ value: 'list', label: 'Daftar' },
			{ value: 'board', label: 'Papan' }
		]}
		onselect={(value) => set({ view: value === 'board' ? value : '', status: '' })}
	/>
</div>

<form
	class="mt-4 grid items-end gap-4 sm:grid-cols-2 lg:grid-cols-4"
	role="search"
	onsubmit={(event) => {
		event.preventDefault();
		set({ q: search.trim() });
	}}
>
	<Field
		label="Cari"
		type="search"
		maxlength={200}
		placeholder="Minimal 2 huruf"
		bind:value={search}
		onchange={() => set({ q: search.trim() })}
	/>
	{#if !board}
		<SelectField
			label="Status"
			bind:value={() => param('status'), (status) => set({ status })}
			options={[
				{ value: '', label: 'Semua status' },
				...columns.map(({ status }) => ({ value: status, label: statusLabel[status] }))
			]}
		/>
	{/if}
	<SelectField
		label="Tipe tugas"
		bind:value={() => param('kind'), (kind) => set({ kind })}
		options={[
			{ value: '', label: 'Semua tipe' },
			...Object.entries(kindLabel).map(([value, label]) => ({ value, label }))
		]}
	/>
	<SelectField
		label="Prioritas"
		bind:value={() => param('priority'), (priority) => set({ priority })}
		options={[
			{ value: '', label: 'Semua prioritas' },
			...Object.entries(priorityLabel).map(([value, label]) => ({ value, label }))
		]}
	/>
	{#if scope === 'team'}
		<SelectField
			label="Penanggung jawab"
			bind:value={() => param('assignee_id'), (assignee_id) => set({ assignee_id })}
			options={[
				{ value: '', label: 'Semua orang' },
				...people.map(({ id, display_name }) => ({ value: id, label: display_name }))
			]}
		/>
	{/if}
	<div class="flex flex-wrap gap-x-4">
		{@render toggle('overdue', 'Terlambat')}
		{@render toggle('archived', 'Arsip')}
	</div>
</form>

<div class="mt-6 grid grid-cols-[minmax(0,1fr)] gap-4">
	{#if board}
		<TaskBoard {columns} {runner} />
	{:else if list.status === 'loading'}
		<div role="status" aria-label="Memuat tugas" class="grid gap-3">
			<Skeleton class="h-24" /><Skeleton class="h-24" />
		</div>
	{:else if list.status === 'failed'}
		<LoadError retry={() => list.reload()} />
	{:else if list.items.length === 0}
		<div class="grid justify-items-center gap-4 rounded-lg border p-8 text-center">
			<p class="text-sm text-muted-foreground">
				{filtered ? 'Tidak ada tugas yang cocok.' : 'Belum ada tugas.'}
			</p>
			{#if !filtered}
				<Button variant="outline" onclick={() => (creating = true)}>Buat tugas pertama</Button>
			{/if}
		</div>
	{:else}
		<ul class="divide-y rounded-lg border">
			{#each list.items as task (task.id)}
				<li class="p-4"><TaskCard {task} {runner} /></li>
			{/each}
		</ul>
		{#if list.cursor}
			<Button variant="outline" disabled={list.loadingMore} onclick={() => list.more()}>
				{list.loadingMore ? 'Memuat…' : 'Muat lagi'}
			</Button>
		{/if}
	{/if}
</div>

{#if creating}
	<TaskDialog
		task={null}
		onclose={() => (creating = false)}
		onsaved={() => {
			creating = false;
			refresh();
		}}
	/>
{/if}
{#if runner.asking?.action === 'request_review'}
	<RequestReviewDialog {runner} task={runner.asking.task} />
{:else if runner.asking}
	<ReasonDialog {runner} {...runner.asking} />
{/if}
