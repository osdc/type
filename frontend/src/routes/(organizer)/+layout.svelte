<script lang="ts">
	import { page } from '$app/state';
	import UserMenu from '$lib/components/UserMenu.svelte';

	let { children, data } = $props();

	const nav = [
		{ href: '/organizer', label: 'Competitions', exact: true },
		{ href: '/organizer/new', label: 'New competition', exact: false }
	];

	function isActive(href: string, exact: boolean): boolean {
		return exact ? page.url.pathname === href : page.url.pathname.startsWith(href);
	}
</script>

<header class="console-bar">
	<div class="left">
		<a class="brand" href="/organizer">⌨ type</a>
		<span class="console-tag">Organizer Console</span>
	</div>
	<nav class="right">
		<a class="btn" href="/">← Player app</a>
		{#if data.player}
			<UserMenu player={data.player} canHost={data.canHost} showConsoleLink={false} />
		{/if}
	</nav>
</header>

<div class="console">
	<aside class="sidebar">
		<nav>
			{#each nav as item (item.href)}
				<a href={item.href} class:active={isActive(item.href, item.exact)}>{item.label}</a>
			{/each}
		</nav>
	</aside>
	<main class="console-main">
		{@render children()}
	</main>
</div>

<style>
	.console-bar {
		display: flex;
		align-items: center;
		justify-content: space-between;
		padding: 0.75rem 1.25rem;
		border-bottom: 1px solid var(--border);
		background: var(--surface);
	}
	.console-bar .left {
		display: flex;
		align-items: center;
		gap: 0.85rem;
	}
	.console-bar .brand {
		font-weight: 700;
		font-size: 1.1rem;
		color: var(--text);
	}
	.console-tag {
		font-size: 0.75rem;
		text-transform: uppercase;
		letter-spacing: 1px;
		color: var(--on-accent);
		background: var(--accent);
		padding: 0.15rem 0.5rem;
		border-radius: 999px;
		font-weight: 600;
	}
	.console-bar .right {
		display: flex;
		align-items: center;
		gap: 1rem;
	}
	.console {
		display: grid;
		grid-template-columns: 200px 1fr;
		min-height: calc(100vh - 57px);
	}
	.sidebar {
		border-right: 1px solid var(--border);
		padding: 1.25rem 0.75rem;
		background: var(--surface);
	}
	.sidebar nav {
		display: flex;
		flex-direction: column;
		gap: 0.25rem;
	}
	.sidebar a {
		color: var(--muted);
		padding: 0.5rem 0.75rem;
		border-radius: var(--radius);
	}
	.sidebar a:hover {
		color: var(--text);
		background: var(--surface-2);
		text-decoration: none;
	}
	.sidebar a.active {
		color: var(--text);
		background: var(--surface-2);
		border-left: 2px solid var(--accent);
	}
	.console-main {
		padding: 2rem;
		max-width: 920px;
	}
</style>
