<script lang="ts">
	import { page } from '$app/state';
	import { logout } from '$lib/session';

	let { children, data } = $props();

	const nav = [
		{ href: '/', label: 'Discover' },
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
		{#if data.player}
			<nav class="tabs">
				{#each nav as item (item.href)}
					<a href={item.href} class:active={isActive(item.href)}>{item.label}</a>
				{/each}
			</nav>
		{/if}
	</div>
	<nav class="right">
		{#if data.player}
			{#if data.canOrganize}
				<a class="btn" href="/organizer">Organizer console →</a>
			{/if}
			<span class="user">
				{#if data.player.avatarUrl}
					<img src={data.player.avatarUrl} alt="" width="24" height="24" />
				{/if}
				{data.player.displayName}
			</span>
			<button onclick={logout}>Log out</button>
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
