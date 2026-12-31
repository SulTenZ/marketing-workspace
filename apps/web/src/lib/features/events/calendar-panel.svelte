<script lang="ts">
	import { onMount } from 'svelte';
	import { SvelteURLSearchParams } from 'svelte/reactivity';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import { ApiError } from '#lib/api/errors.js';
	import type { operations } from '#lib/api/generated/schema.js';
	import LoadError from '#lib/components/feedback/load-error.svelte';
	import SelectField from '#lib/components/feedback/select-field.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { todayWita } from '#lib/features/tasks/deadline.js';
	import ScopeToggle from '#lib/features/tasks/scope-toggle.svelte';
	import { activePeople, type Person } from '#lib/features/tasks/tasks.svelte.js';
	import { PagedList } from '#lib/shared/paged.svelte.js';
	import { poll } from '#lib/shared/poll.js';
	import CalendarGrid from './calendar-grid.svelte';
	import EventDialog from './event-dialog.svelte';
	import {
		categoryColor,
		categoryLabel,
		hijriMonth,
		type CalendarItem,
		type Event,
		type HijriDate
	} from './events.js';
	import { addDays, period, scheduleLabel } from './schedule.js';

	type Query = NonNullable<operations['getCalendar']['parameters']['query']>;
	const session = getSession();

	// URL adalah sumber tampilan, sehingga kembali dari detail membuka bulan yang sama.
	const param = (name: string) => page.url.searchParams.get(name) ?? '';
	const view = $derived(param('view') === 'week' ? 'week' : 'month');
	const valid = (value: string) =>
		/^20\d\d-\d\d-\d\d$/.test(value) && !Number.isNaN(Date.parse(value));
	const date = $derived(valid(param('date')) ? addDays(param('date'), 0) : todayWita());
	const shown = $derived(period(view, date));

	let items = $state.raw<CalendarItem[]>([]);
	let hijri = $state.raw<HijriDate[]>([]);
	let status = $state<'loading' | 'ready' | 'failed'>('loading');
	let picked = $state.raw<{ date?: string; time?: string } | null>(null);
	let people = $state.raw<Person[]>([]);
	let latest = 0;

	async function load(quiet = false) {
		const generation = ++latest;
		if (!quiet) status = 'loading';
		const query = {
			start: shown.start,
			end: shown.end,
			category: param('category') ? [param('category')] : undefined,
			pic_id: param('pic_id') || undefined
		} as Query;
		try {
			const { data } = await session.api.GET('/calendar', { params: { query } });
			// Respons untuk bulan atau filter sebelumnya diabaikan.
			if (generation !== latest) return;
			items = data!.data.items;
			hijri = data!.data.hijri_dates;
			status = 'ready';
		} catch (error) {
			if (!(error instanceof ApiError)) throw error;
			if (generation === latest && !quiet) status = 'failed';
		}
	}
	$effect(() => {
		void page.url.search;
		void load();
	});
	onMount(() => poll(() => void load(true)));

	activePeople(session).then(
		(active) => (people = active),
		(error) => {
			// Tanpa daftar ini hanya filter penanggung jawab yang tidak tersedia.
			if (!(error instanceof ApiError)) throw error;
		}
	);
	const archive = new PagedList<Event>(
		async (cursor) =>
			(await session.api.GET('/events', { params: { query: { archived: true, cursor } } })).data!
	);

	function set(changes: Record<string, string>) {
		const next = new SvelteURLSearchParams(page.url.search);
		for (const [name, value] of Object.entries(changes)) {
			if (value) next.set(name, value);
			else next.delete(name);
		}
		void goto(resolve(`/(app)/calendar?${next}`), { replace: true, reset: false });
	}

	const estimated = $derived(hijri.some(({ is_estimate }) => is_estimate));
	/** Bulan Hijriyah yang dilewati rentang tampil, tanpa tanggal bulan tetangga. */
	const hijriTitle = $derived.by(() => {
		const inside = hijri.filter(
			({ gregorian_date }) => view === 'week' || gregorian_date.startsWith(date.slice(0, 7))
		);
		const first = inside[0];
		const last = inside.at(-1);
		if (!first || !last) return '';
		const end = `${hijriMonth(last)} ${last.hijri_year} H${estimated ? ' (perkiraan)' : ''}`;
		if (first.hijri_month === last.hijri_month) return end;
		const year = first.hijri_year === last.hijri_year ? '' : ` ${first.hijri_year} H`;
		return `${hijriMonth(first)}${year} – ${end}`;
	});
</script>

<div class="flex flex-wrap items-center justify-between gap-3">
	<h1 class="text-2xl font-semibold tracking-tight">Kalender</h1>
	<Button onclick={() => (picked = {})}>Tambah event</Button>
</div>

<div class="mt-6 flex flex-wrap items-end justify-between gap-4">
	<div class="flex flex-wrap items-center gap-2">
		<Button variant="outline" onclick={() => set({ date: shown.previous })}>Sebelumnya</Button>
		<Button variant="outline" onclick={() => set({ date: '' })}>Hari ini</Button>
		<Button variant="outline" onclick={() => set({ date: shown.next })}>Berikutnya</Button>
	</div>
	<ScopeToggle
		label="Tampilan"
		value={view}
		options={[
			{ value: 'month', label: 'Bulan' },
			{ value: 'week', label: 'Minggu' }
		]}
		onselect={(value) => set({ view: value === 'week' ? value : '' })}
	/>
</div>
<div class="mt-4 grid gap-4 sm:grid-cols-2 lg:max-w-xl">
	<SelectField
		label="Kategori"
		bind:value={() => param('category'), (category) => set({ category })}
		options={[
			{ value: '', label: 'Semua kategori' },
			...Object.entries(categoryLabel).map(([value, label]) => ({ value, label }))
		]}
	/>
	<SelectField
		label="Penanggung jawab"
		bind:value={() => param('pic_id'), (pic_id) => set({ pic_id })}
		options={[
			{ value: '', label: 'Semua orang' },
			...people.map(({ id, display_name }) => ({ value: id, label: display_name }))
		]}
	/>
</div>

<section class="mt-6 grid grid-cols-[minmax(0,1fr)] gap-3" aria-labelledby="judul-periode">
	<div aria-live="polite">
		<h2 id="judul-periode" class="text-lg font-medium">{shown.title}</h2>
		<p class="min-h-5 text-sm text-muted-foreground">
			{hijriTitle}{status === 'loading' ? ' · Memuat…' : ''}
		</p>
	</div>
	{#if status === 'failed'}<LoadError retry={() => load()} />{/if}
	<!-- Minggu punya tujuh kolom berjam; di layar kecil digeser ke samping agar tetap terbaca. -->
	<div
		class="overflow-x-auto"
		class:opacity-60={status === 'loading'}
		aria-busy={status === 'loading'}
	>
		<div class={view === 'week' ? 'min-w-176' : ''}>
			<CalendarGrid
				{view}
				{date}
				{items}
				{hijri}
				onpick={(day, time) => (picked = { date: day, time })}
				onopen={(url) => void goto(url)}
			/>
		</div>
	</div>
	<ul class="flex flex-wrap gap-x-4 gap-y-1 text-sm" aria-label="Keterangan warna">
		{#each Object.entries(categoryLabel) as [category, label] (category)}
			<li class="flex items-center gap-2">
				<span
					class="size-3 rounded-sm"
					style:background={categoryColor[category as keyof typeof categoryColor]}
				></span>{label}
			</li>
		{/each}
	</ul>
	<p class="text-sm text-muted-foreground">
		Jam memakai WITA. Angka kecil adalah tanggal {estimated
			? 'Hijriyah perkiraan dari hitungan rumus dan bisa berbeda sehari dari penetapan resmi'
			: 'Hijriyah'}; bukan jadwal ibadah.
	</p>
</section>

<details
	class="mt-6 rounded-lg border p-4 text-sm"
	ontoggle={(event) => event.currentTarget.open && void archive.reload()}
>
	<summary class="cursor-pointer font-medium">Event diarsipkan</summary>
	{#if archive.status === 'failed'}
		<LoadError retry={() => archive.reload()} />
	{:else if archive.status === 'loading'}
		<p class="mt-3 text-muted-foreground">Memuat…</p>
	{:else}
		<ul class="mt-3 grid gap-2">
			{#each archive.items as event (event.id)}
				<li class="wrap-anywhere">
					<a
						href={resolve('/(app)/events/[id]', { id: event.id })}
						class="rounded-sm underline underline-offset-4 outline-none focus-visible:ring-3 focus-visible:ring-ring"
						>{event.title}</a
					>
					<span class="text-muted-foreground">· {scheduleLabel(event)}</span>
				</li>
			{:else}
				<li class="text-muted-foreground">Belum ada event yang diarsipkan.</li>
			{/each}
		</ul>
		{#if archive.cursor}
			<Button
				variant="outline"
				class="mt-3"
				disabled={archive.loadingMore}
				onclick={() => archive.more()}>{archive.loadingMore ? 'Memuat…' : 'Muat lagi'}</Button
			>
		{/if}
	{/if}
</details>

{#if picked}
	<EventDialog
		event={null}
		{...picked}
		onclose={() => (picked = null)}
		onsaved={() => {
			picked = null;
			void load(true);
		}}
	/>
{/if}
