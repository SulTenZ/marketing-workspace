<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';

	let {
		message = 'Data tidak dapat dimuat. Periksa koneksi Anda.',
		retry
	}: { message?: string; retry: () => void } = $props();
</script>

<div role="alert" class="grid justify-items-center gap-4 rounded-lg border p-8 text-center">
	<p class="text-sm text-muted-foreground">{message}</p>
	<Button variant="outline" onclick={retry}>Coba lagi</Button>
</div>
