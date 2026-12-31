<script lang="ts">
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { formatInstant } from '#lib/shared/format.js';
	import type { Task } from './tasks.svelte.js';

	let { reviews }: { reviews: Task['reviews'] } = $props();
	const label = {
		pending: 'Menunggu keputusan',
		approved: 'Disetujui',
		changes_requested: 'Perlu revisi',
		cancelled: 'Dibatalkan'
	} as const;
</script>

<section class="grid gap-3" aria-labelledby="judul-review">
	<h2 id="judul-review" class="text-lg font-medium">Review</h2>
	<ol class="divide-y rounded-lg border text-sm">
		{#each reviews as review (review.id)}
			<li class="grid gap-2 p-4 wrap-anywhere">
				<p class="flex flex-wrap items-center gap-2">
					<span class="font-medium">Kiriman ke-{review.round}</span>
					<Badge variant={review.status === 'changes_requested' ? 'destructive' : 'secondary'}
						>{label[review.status]}</Badge
					>
				</p>
				{#if review.note}<p class="whitespace-pre-wrap">{review.note}</p>{/if}
				<p class="text-muted-foreground">
					{review.requested_by.display_name} meminta review {review.reviewer.display_name} · {formatInstant(
						review.decided_at ?? review.requested_at
					)}
				</p>
			</li>
		{/each}
	</ol>
</section>
