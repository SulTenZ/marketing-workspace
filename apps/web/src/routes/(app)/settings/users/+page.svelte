<script lang="ts">
	import SupervisorOnly from '#lib/features/settings/supervisor-only.svelte';
	import UsersPanel from '#lib/features/settings/users-panel.svelte';
</script>

<svelte:head><title>Pengguna · Unggulmart Marketing Workspace</title></svelte:head>

<SupervisorOnly><UsersPanel /></SupervisorOnly>
