<script lang="ts">
	import { Alert, AlertDescription } from '#lib/components/ui/alert/index.js';

	let { message }: { message: string | null } = $props();
</script>

{#if message}
	<Alert variant="destructive">
		<AlertDescription>{message}</AlertDescription>
	</Alert>
{/if}
