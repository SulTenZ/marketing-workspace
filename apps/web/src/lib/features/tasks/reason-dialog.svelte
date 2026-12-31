<script lang="ts">
	import FormDialog from '#lib/components/feedback/form-dialog.svelte';
	import TextAreaField from '#lib/components/feedback/text-area-field.svelte';
	import {
		transitionLabel,
		type TaskRunner,
		type TaskSummary,
		type Transition
	} from './tasks.svelte.js';

	let { runner, task, action }: { runner: TaskRunner; task: TaskSummary; action: Transition } =
		$props();
	let reason = $state('');
	const label = $derived(action === 'request_changes' ? 'Catatan revisi' : 'Alasan');
</script>

<FormDialog
	title={transitionLabel[action]}
	description="TASK-{task.number} · {task.title}. Alasan tersimpan di riwayat tugas."
	submitLabel={transitionLabel[action]}
	form={runner.form}
	dirty={reason !== ''}
	onsubmit={() => runner.run(task, action, reason.trim())}
	onclose={() => (runner.asking = null)}
>
	<TextAreaField
		{label}
		maxlength={5000}
		bind:value={reason}
		error={runner.form.error?.fields.reason ?? runner.form.error?.fields.note}
	/>
</FormDialog>
