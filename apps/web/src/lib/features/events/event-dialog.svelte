<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { ApiError } from '#lib/api/errors.js';
	import Field from '#lib/components/feedback/field.svelte';
	import FormDialog from '#lib/components/feedback/form-dialog.svelte';
	import SelectField from '#lib/components/feedback/select-field.svelte';
	import TextAreaField from '#lib/components/feedback/text-area-field.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { todayWita } from '#lib/features/tasks/deadline.js';
	import { activePeople, type Person } from '#lib/features/tasks/tasks.svelte.js';
	import { FormState, mergeDraft } from '#lib/shared/form.svelte.js';
	import { categoryLabel, scaleLabel, type Event } from './events.js';
	import { fromInputs, toInputs } from './schedule.js';

	let {
		event,
		date,
		time = '',
		onclose,
		onsaved
	}: {
		event: Event | null;
		/** Tanggal dan jam WITA yang dipilih di kalender. */
		date?: string;
		time?: string;
		onclose: () => void;
		onsaved: (event: Event) => void;
	} = $props();

	const session = getSession();
	const form = new FormState();
	function blank() {
		const day = date ?? todayWita();
		// Pukul 23.xx berakhir 23.59 agar tetap pada hari yang sama.
		const hour = Number(time.slice(0, 2)) + 1;
		const endTime = hour > 23 ? '23:59' : `${String(hour).padStart(2, '0')}${time.slice(2)}`;
		return {
			allDay: !time,
			startDate: day,
			endDate: day,
			startTime: time,
			endTime: time && endTime
		};
	}
	const toDraft = (from: Event | null) => ({
		title: from?.title ?? '',
		description: from?.description ?? '',
		category: from?.category ?? ('event' as const),
		scale: from?.scale ?? ('small' as const),
		pic_id: from?.pic.id ?? session.user!.id,
		location: from?.location ?? '',
		...(from ? toInputs(from) : blank())
	});
	type Draft = ReturnType<typeof toDraft>;

	// Dialog dibuat ulang setiap dibuka; dasar hanya berganti lewat rebase().
	// svelte-ignore state_referenced_locally
	let base = $state.raw(event);
	// svelte-ignore state_referenced_locally
	let draft = $state(toDraft(event));
	let reason = $state('');
	let people = $state.raw<Person[]>([]);
	let notes = $state.raw<Partial<Draft>>({});
	const before = $derived(toDraft(base));
	const dirty = $derived(JSON.stringify(draft) !== JSON.stringify(before));
	const errors = $derived(form.error?.fields ?? {});

	const options = $derived.by(() => {
		const known = [...people];
		for (const person of [base?.pic, session.user]) {
			if (person && !known.some(({ id }) => id === person.id)) known.unshift(person as Person);
		}
		return known.map(({ id, display_name }) => ({
			value: id,
			label: id === session.user!.id ? `${display_name} (saya)` : display_name
		}));
	});
	activePeople(session).then(
		(active) => (people = active),
		(error) => {
			if (!(error instanceof ApiError)) throw error;
			toast.error('Daftar penanggung jawab tidak dapat dimuat.');
		}
	);

	const schedule = ({ allDay, startDate, endDate, startTime, endTime }: Draft) =>
		fromInputs({ allDay, startDate, endDate, startTime, endTime });

	/** Hanya field yang benar-benar diubah yang dikirim; jadwal selalu dikirim utuh. */
	function changes() {
		const moved = JSON.stringify(schedule(draft)) !== JSON.stringify(schedule(before));
		return {
			...(draft.title !== before.title && { title: draft.title.trim() }),
			...(draft.description !== before.description && { description: draft.description }),
			...(draft.category !== before.category && { category: draft.category }),
			...(draft.scale !== before.scale && { scale: draft.scale }),
			...(draft.pic_id !== before.pic_id && { pic_id: draft.pic_id }),
			...(draft.location !== before.location && { location: draft.location.trim() }),
			...(moved && schedule(draft))
		};
	}

	async function save() {
		let result: Event;
		const saved = await form.submit([base?.version, draft, reason], async (key) => {
			const header = { 'Idempotency-Key': key };
			const { title, description, category, scale, pic_id, location } = draft;
			const { data } = base
				? await session.api.PATCH('/events/{id}', {
						params: { path: { id: base.id }, header },
						body: {
							...changes(),
							expected_version: base.version,
							...(base.needs_override_reason && { admin_override_reason: reason.trim() })
						}
					})
				: await session.api.POST('/events', {
						params: { header },
						body: {
							title: title.trim(),
							description,
							category,
							scale,
							pic_id,
							location: location.trim(),
							...schedule(draft)
						}
					});
			result = data!.data;
		});
		if (!saved) return;
		toast.success(event ? 'Perubahan disimpan.' : 'Event dibuat.');
		onsaved(result!);
	}

	/** Memakai data terbaru sebagai dasar tanpa membuang isian yang sudah diketik. */
	async function rebase() {
		try {
			const { data } = await session.api.GET('/events/{id}', {
				params: { path: { id: base!.id } }
			});
			notes = mergeDraft(draft, before, toDraft(data!.data));
			base = data!.data;
			form.error = null;
		} catch (error) {
			if (!(error instanceof ApiError)) throw error;
			form.error = error;
		}
	}
	const note = (value?: string) =>
		value === undefined ? undefined : `Di server sekarang: ${value || '(kosong)'}`;
	const choices = (labels: Record<string, string>) =>
		Object.entries(labels).map(([value, label]) => ({ value, label }));
	// Tenggat tugas bukan kategori event.
	const categories = choices(categoryLabel).filter(({ value }) => value !== 'task');
</script>

<FormDialog
	title={event ? 'Ubah event' : 'Tambah event'}
	description={event
		? 'Perubahan tercatat di riwayat event.'
		: 'Event tampil di kalender seluruh tim.'}
	submitLabel={event ? 'Simpan' : 'Buat event'}
	{form}
	{dirty}
	onsubmit={save}
	{onclose}
>
	{#if form.error?.code === 'VERSION_CONFLICT'}
		<Button variant="outline" onclick={rebase}>Muat data terbaru, simpan isian saya</Button>
	{/if}
	<Field
		label="Judul"
		autocomplete="off"
		maxlength={160}
		bind:value={draft.title}
		error={errors.title}
		hint={note(notes.title)}
	/>
	<div class="grid items-start gap-4 sm:grid-cols-2">
		<SelectField
			label="Kategori"
			bind:value={draft.category}
			error={errors.category}
			hint={note(notes.category && categoryLabel[notes.category])}
			options={categories}
		/>
		<SelectField
			label="Skala"
			bind:value={draft.scale}
			error={errors.scale}
			hint={note(notes.scale && scaleLabel[notes.scale])}
			options={choices(scaleLabel)}
		/>
	</div>
	<label class="flex min-h-9 items-center gap-2 text-sm">
		<input type="checkbox" class="size-4 accent-primary" bind:checked={draft.allDay} />
		Seharian
	</label>
	<div class="grid items-start gap-4 sm:grid-cols-2">
		<Field
			label="Tanggal mulai"
			type="date"
			bind:value={
				() => draft.startDate,
				(value) => {
					draft.startDate = value;
					if (draft.endDate < value) draft.endDate = value;
				}
			}
			error={errors.start_date ?? (draft.allDay ? undefined : errors.starts_at)}
			hint={note(notes.startDate)}
		/>
		{#if !draft.allDay}
			<Field
				label="Jam mulai (WITA)"
				type="time"
				bind:value={draft.startTime}
				hint={note(notes.startTime)}
			/>
		{/if}
		<Field
			label="Tanggal selesai"
			type="date"
			bind:value={draft.endDate}
			error={errors.end_date ?? (draft.allDay ? undefined : errors.ends_at)}
			hint={note(notes.endDate)}
		/>
		{#if !draft.allDay}
			<Field
				label="Jam selesai (WITA)"
				type="time"
				bind:value={draft.endTime}
				hint={note(notes.endTime)}
			/>
		{/if}
	</div>
	<SelectField
		label="Penanggung jawab"
		bind:value={draft.pic_id}
		error={errors.pic_id}
		hint={note(notes.pic_id && options.find(({ value }) => value === notes.pic_id)?.label)}
		{options}
	/>
	<Field
		label="Lokasi (opsional)"
		maxlength={500}
		bind:value={draft.location}
		error={errors.location}
		hint={note(notes.location)}
	/>
	<TextAreaField
		label="Deskripsi (opsional)"
		maxlength={20000}
		bind:value={draft.description}
		error={errors.description}
		hint={note(notes.description)}
	/>
	{#if base?.needs_override_reason}
		<TextAreaField
			label="Alasan perubahan"
			hint="Wajib karena Anda bukan pembuat atau penanggung jawab event ini."
			maxlength={5000}
			bind:value={reason}
			error={errors.admin_override_reason}
		/>
	{/if}
</FormDialog>
