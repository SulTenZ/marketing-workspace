<script lang="ts">
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import AuthCard from '#lib/components/layout/auth-card.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
</script>

<AuthCard
	title={page.status === 404 ? 'Halaman tidak ditemukan' : 'Terjadi kesalahan'}
	description={page.status === 404
		? 'Alamat ini tidak tersedia atau sudah dipindahkan.'
		: 'Muat ulang halaman, lalu coba lagi.'}
>
	<Button href={resolve('/(app)')}>Ke Beranda</Button>
</AuthCard>
