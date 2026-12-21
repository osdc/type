<script lang="ts">
	import { page } from '$app/state';
	import ThemePicker from '$lib/components/ThemePicker.svelte';
	import UserMenu from '$lib/components/UserMenu.svelte';

	let { children, data } = $props();

	const nav = [
		{ href: '/', label: 'Practice', public: true },
		{ href: '/discover', label: 'Discover', public: true },
		{ href: '/join', label: 'Join by code' },
		{ href: '/me', label: 'My competitions' }
	];

	function isActive(href: string): boolean {
		return href === '/' ? page.url.pathname === '/' : page.url.pathname.startsWith(href);
	}
</script>

<header class="topbar">
	<div class="left">
		<a class="brand" href="/">⌨ type</a>
		<nav class="tabs">
			{#each nav.filter((item) => data.player || item.public) as item (item.href)}
				<a href={item.href} class:active={isActive(item.href)}>{item.label}</a>
			{/each}
		</nav>
	</div>
	<nav class="right">
		<ThemePicker />
		{#if data.player}
			{#if data.canHost}
				<a class="btn" href="/organizer">Host →</a>
			{/if}
			<UserMenu player={data.player} canHost={data.canHost} />
		{:else}
			<a class="btn primary" href="/auth/github/login">Sign in with GitHub</a>
		{/if}
	</nav>
</header>

<main>
	{@render children()}
</main>

<style>
	.left {
		display: flex;
		align-items: center;
		gap: 1.5rem;
	}
	.tabs {
		display: flex;
		gap: 1rem;
	}
	.tabs a {
		color: var(--muted);
		padding: 0.25rem 0;
		border-bottom: 2px solid transparent;
	}
	.tabs a:hover {
		color: var(--text);
		text-decoration: none;
	}
	.tabs a.active {
		color: var(--text);
		border-bottom-color: var(--accent);
	}
	.right {
		display: flex;
		align-items: center;
		gap: 1rem;
	}
</style>
