<script lang="ts">
	import AuditPanel from '#lib/features/settings/audit-panel.svelte';
	import ReminderForm from '#lib/features/settings/reminder-form.svelte';
	import SupervisorOnly from '#lib/features/settings/supervisor-only.svelte';
</script>

<svelte:head><title>Pengaturan · Unggulmart Marketing Workspace</title></svelte:head>

<SupervisorOnly>
	<h1 class="text-2xl font-semibold tracking-tight">Pengaturan</h1>
	<ReminderForm />
	<AuditPanel />
</SupervisorOnly>
