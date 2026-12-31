<script lang="ts">
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import CalendarIcon from '@lucide/svelte/icons/calendar-days';
	import ListTodoIcon from '@lucide/svelte/icons/list-todo';
	import HouseIcon from '@lucide/svelte/icons/house';
	import SettingsIcon from '@lucide/svelte/icons/settings';
	import UserIcon from '@lucide/svelte/icons/user';
	import UsersIcon from '@lucide/svelte/icons/users';
	import type { SessionUser } from '#lib/features/auth/session.svelte.js';
	import { roleLabel } from '#lib/shared/format.js';

	let { user, children }: { user: SessionUser; children: Snippet } = $props();

	const links = $derived([
		{ href: resolve('/(app)'), label: 'Beranda', icon: HouseIcon },
		{ href: resolve('/(app)/tasks'), label: 'Tugas', icon: ListTodoIcon },
		{ href: resolve('/(app)/calendar'), label: 'Kalender', icon: CalendarIcon },
		{ href: resolve('/(app)/settings/profile'), label: 'Profil', icon: UserIcon },
		...(user.role === 'supervisor'
			? [
					{ href: resolve('/(app)/settings/users'), label: 'Pengguna', icon: UsersIcon },
					{ href: resolve('/(app)/settings/workspace'), label: 'Pengaturan', icon: SettingsIcon }
				]
			: [])
	]);
</script>

{#snippet navigation(items: typeof links, itemClass: string)}
	{#each items as link (link.href)}
		<!-- eslint-disable svelte/no-navigation-without-resolve -- href sudah melalui resolve() -->
		<a
			href={link.href}
			aria-current={page.url.pathname === link.href || page.url.pathname.startsWith(`${link.href}/`)
				? 'page'
				: undefined}
			class="flex items-center rounded-md text-muted-foreground outline-none hover:bg-accent hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring aria-[current=page]:bg-accent aria-[current=page]:font-medium aria-[current=page]:text-foreground {itemClass}"
		>
			<link.icon class="size-5 shrink-0" aria-hidden="true" />
			{link.label}
		</a>
		<!-- eslint-enable svelte/no-navigation-without-resolve -->
	{/each}
{/snippet}

<a
	href="#konten"
	class="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:bg-background focus:p-3 focus:shadow"
>
	Lewati ke konten
</a>
<div class="min-h-dvh md:grid md:grid-cols-[15rem_minmax(0,1fr)]">
	<aside
		class="sticky top-0 hidden h-dvh flex-col gap-6 border-r bg-sidebar p-4 md:flex"
		aria-label="Sidebar"
	>
		<p class="px-3 pt-2 leading-tight font-semibold">
			Unggulmart
			<span class="block text-sm font-normal text-muted-foreground">Marketing Workspace</span>
		</p>
		<nav aria-label="Menu utama" class="grid gap-1">
			{@render navigation(links, 'gap-3 px-3 py-2 text-sm')}
		</nav>
		<p class="mt-auto truncate border-t px-3 pt-4 text-sm">
			{user.display_name}
			<span class="block text-muted-foreground">{roleLabel[user.role]}</span>
		</p>
	</aside>
	<main id="konten" tabindex="-1" class="mx-auto w-full max-w-5xl p-4 pb-24 outline-none md:p-8">
		{@render children()}
	</main>
	<nav
		aria-label="Menu utama seluler"
		class="fixed inset-x-0 bottom-0 z-40 grid auto-cols-fr grid-flow-col gap-1 border-t bg-background p-1 pb-[max(0.25rem,env(safe-area-inset-bottom))] md:hidden"
	>
		<!-- Pengguna dan Pengaturan dibuka dari Profil agar label tetap terbaca di layar kecil. -->
		{@render navigation(links.slice(0, 4), 'min-h-12 flex-col justify-center gap-0.5 text-xs')}
	</nav>
</div>
