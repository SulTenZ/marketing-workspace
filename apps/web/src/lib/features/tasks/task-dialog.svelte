<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { ApiError } from '#lib/api/errors.js';
	import Field from '#lib/components/feedback/field.svelte';
	import FormDialog from '#lib/components/feedback/form-dialog.svelte';
	import SelectField from '#lib/components/feedback/select-field.svelte';
	import TextAreaField from '#lib/components/feedback/text-area-field.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { FormState } from '#lib/shared/form.svelte.js';
	import { fromInputs, toInputs } from './deadline.js';
	import {
		activePeople,
		kindLabel,
		mustReview,
		priorityLabel,
		type Person,
		type Task
	} from './tasks.svelte.js';

	let {
		task,
		onclose,
		onsaved
	}: { task: Task | null; onclose: () => void; onsaved: (task: Task) => void } = $props();

	const session = getSession();
	const form = new FormState();
	const toDraft = (from: Task | null) => ({
		kind: from?.kind ?? ('other' as const),
		title: from?.title ?? '',
		description: from?.description ?? '',
		assignee_id: from?.assignee.id ?? session.user!.id,
		priority: from?.priority ?? ('medium' as const),
		...toInputs(from ?? {})
	});
	type Draft = ReturnType<typeof toDraft>;

	// Dialog dibuat ulang setiap dibuka; dasar hanya berganti lewat rebase().
	// svelte-ignore state_referenced_locally
	let base = $state.raw(task);
	// svelte-ignore state_referenced_locally
	let draft = $state(toDraft(task));
	let reason = $state('');
	let people = $state.raw<Person[]>([]);
	let notes = $state.raw<Partial<Draft>>({});
	const dirty = $derived(JSON.stringify(draft) !== JSON.stringify(toDraft(base)));
	const errors = $derived(form.error?.fields ?? {});

	const options = $derived.by(() => {
		const known = [...people];
		for (const person of [base?.assignee, session.user]) {
			if (person && !known.some(({ id }) => id === person.id)) known.unshift(person as Person);
		}
		return known.map(({ id, display_name }) => ({
			value: id,
			label: id === session.user!.id ? `${display_name} (saya)` : display_name
		}));
	});
	const published = (kind?: string) => kind === 'content' || kind === 'flyer';
	// Server menolak Staff yang mengganti Konten atau Flyer ke tipe tanpa review wajib.
	const kinds = $derived(
		Object.entries(kindLabel)
			.filter(
				([kind]) => session.user!.role === 'supervisor' || !published(base?.kind) || published(kind)
			)
			.map(([value, label]) => ({ value, label }))
	);
	const reviewed = $derived(
		published(draft.kind) && people.find(({ id }) => id === draft.assignee_id)?.role === 'staff'
	);
	const nameOf = (id?: string) => options.find(({ value }) => value === id)?.label;

	async function loadPeople() {
		try {
			people = await activePeople(session);
		} catch (error) {
			if (!(error instanceof ApiError)) throw error;
			toast.error('Daftar penanggung jawab tidak dapat dimuat.');
		}
	}
	void loadPeople();

	/** Hanya field yang benar-benar diubah yang dikirim, agar perubahan orang lain tetap utuh. */
	function changes() {
		const before = toDraft(base);
		const deadline = draft.date !== before.date || draft.time !== before.time;
		return {
			...(draft.kind !== before.kind && { kind: draft.kind }),
			...(draft.title !== before.title && { title: draft.title.trim() }),
			...(draft.description !== before.description && { description: draft.description }),
			...(draft.assignee_id !== before.assignee_id && { assignee_id: draft.assignee_id }),
			...(draft.priority !== before.priority && { priority: draft.priority }),
			...(deadline && fromInputs(draft.date, draft.time))
		};
	}

	async function save() {
		if (draft.time && !draft.date) {
			form.error = new ApiError(422, 'VALIDATION_FAILED', 'Periksa kembali isian Anda.', {
				due_date: 'Isi tanggal untuk jam tersebut.'
			});
			return;
		}
		let result: Task;
		const saved = await form.submit([base?.version, draft, reason], async (key) => {
			const header = { 'Idempotency-Key': key };
			const { data } = base
				? await session.api.PATCH('/tasks/{id}', {
						params: { path: { id: base.id }, header },
						body: {
							...changes(),
							expected_version: base.version,
							...(base.needs_override_reason && { admin_override_reason: reason.trim() })
						}
					})
				: await session.api.POST('/tasks', {
						params: { header },
						body: {
							kind: draft.kind,
							title: draft.title.trim(),
							description: draft.description,
							assignee_id: draft.assignee_id,
							priority: draft.priority,
							...fromInputs(draft.date, draft.time)
						}
					});
			result = data!.data;
		});
		if (!saved) return;
		toast.success(task ? 'Perubahan disimpan.' : 'Tugas dibuat.');
		onsaved(result!);
	}

	/** Memakai data terbaru sebagai dasar tanpa membuang isian yang sudah diketik. */
	async function rebase() {
		try {
			const { data } = await session.api.GET('/tasks/{id}', {
				params: { path: { id: base!.id } }
			});
			const old = toDraft(base);
			const next = toDraft(data!.data);
			const conflicts: Record<string, string> = {};
			for (const name of Object.keys(next) as (keyof Draft)[]) {
				if (draft[name] === old[name]) Object.assign(draft, { [name]: next[name] });
				else if (next[name] !== old[name] && next[name] !== draft[name]) {
					conflicts[name] = next[name] || '(kosong)';
				}
			}
			notes = conflicts;
			base = data!.data;
			form.error = null;
		} catch (error) {
			if (!(error instanceof ApiError)) throw error;
			form.error = error;
		}
	}
	const note = (value?: string) => (value ? `Di server sekarang: ${value}` : undefined);
</script>

<FormDialog
	title={task ? `Ubah TASK-${task.number}` : 'Tambah tugas'}
	description={task
		? 'Perubahan tercatat di riwayat tugas.'
		: 'Tugas baru dimulai sebagai Belum Dimulai.'}
	submitLabel={task ? 'Simpan' : 'Buat tugas'}
	{form}
	{dirty}
	onsubmit={save}
	{onclose}
>
	{#if form.error?.code === 'VERSION_CONFLICT'}
		<Button variant="outline" onclick={rebase}>Muat data terbaru, simpan isian saya</Button>
	{/if}
	<SelectField
		label="Tipe tugas"
		bind:value={draft.kind}
		error={errors.kind}
		hint={note(notes.kind && kindLabel[notes.kind]) ?? (reviewed ? mustReview : undefined)}
		options={kinds}
	/>
	<Field
		label="Judul"
		autocomplete="off"
		maxlength={160}
		bind:value={draft.title}
		error={errors.title}
		hint={note(notes.title)}
	/>
	<TextAreaField
		label="Deskripsi (opsional)"
		maxlength={20000}
		bind:value={draft.description}
		error={errors.description}
		hint={note(notes.description)}
	/>
	<SelectField
		label="Penanggung jawab"
		bind:value={draft.assignee_id}
		error={errors.assignee_id}
		hint={note(nameOf(notes.assignee_id))}
		{options}
	/>
	<SelectField
		label="Prioritas"
		bind:value={draft.priority}
		error={errors.priority}
		hint={note(notes.priority && priorityLabel[notes.priority])}
		options={Object.entries(priorityLabel).map(([value, label]) => ({ value, label }))}
	/>
	<div class="grid items-start gap-4 sm:grid-cols-2">
		<Field
			label="Tenggat (opsional)"
			type="date"
			bind:value={draft.date}
			error={errors.due_date ?? errors.due_at}
			hint={note(notes.date)}
		/>
		<Field
			label="Jam WITA (opsional)"
			type="time"
			bind:value={draft.time}
			hint={note(notes.time) ?? 'Kosong berarti sampai akhir hari.'}
		/>
	</div>
	{#if base?.needs_override_reason}
		<TextAreaField
			label="Alasan perubahan"
			hint="Wajib karena Anda bukan pembuat atau penanggung jawab tugas ini."
			maxlength={5000}
			bind:value={reason}
			error={errors.admin_override_reason}
		/>
	{/if}
</FormDialog>
