<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { ApiError } from '#lib/api/errors.js';
	import FormDialog from '#lib/components/feedback/form-dialog.svelte';
	import SelectField from '#lib/components/feedback/select-field.svelte';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { activePeople, type Person, type TaskRunner, type TaskSummary } from './tasks.svelte.js';

	let { runner, task }: { runner: TaskRunner; task: TaskSummary } = $props();
	const session = getSession();
	let people = $state.raw<Person[]>([]);
	let reviewer = $state('');

	async function load() {
		try {
			people = (await activePeople(session)).filter(
				({ id, role }) =>
					id !== task.assignee.id && (!task.requires_review || role === 'supervisor')
			);
			const known = people.find(({ id }) => id === task.reviewer?.id);
			reviewer = known?.id ?? (people.length === 1 ? people[0].id : '');
		} catch (error) {
			if (!(error instanceof ApiError)) throw error;
			toast.error('Daftar reviewer tidak dapat dimuat.');
		}
	}
	void load();
</script>

<FormDialog
	title="Minta Review"
	description="TASK-{task.number} · {task.title}. Isi tugas terkunci sampai reviewer memutuskan."
	submitLabel="Minta Review"
	form={runner.form}
	dirty={false}
	onsubmit={() => runner.run(task, 'request_review', reviewer)}
	onclose={() => (runner.asking = null)}
>
	<SelectField
		label="Reviewer"
		bind:value={reviewer}
		error={runner.form.error?.fields.reviewer_id}
		hint={task.requires_review
			? 'Konten dan flyer dari Staff harus disetujui Supervisor.'
			: undefined}
		options={[
			{ value: '', label: 'Pilih reviewer' },
			...people.map(({ id, display_name }) => ({ value: id, label: display_name }))
		]}
	/>
</FormDialog>
