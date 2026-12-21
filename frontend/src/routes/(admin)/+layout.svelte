<script lang="ts">
	import { onMount, setContext } from 'svelte';
	import { page } from '$app/state';
	import { ApiError } from '$lib/api';
	import { admin } from '$lib/admin';

	let { children } = $props();

	let checking = $state(true);
	let authed = $state(false);

	let username = $state('');
	let password = $state('');
	let loginError = $state('');

	const nav = [
		{ href: '/admin', label: 'Dashboard', exact: true },
		{ href: '/admin/users', label: 'Users', exact: false },
		{ href: '/admin/competitions', label: 'Competitions', exact: false },
		{ href: '/admin/settings', label: 'Settings', exact: false },
		{ href: '/admin/audit', label: 'Audit log', exact: false }
	];

	function isActive(href: string, exact: boolean): boolean {
		return exact ? page.url.pathname === href : page.url.pathname.startsWith(href);
	}

	// Child pages call this when an admin request 401s (session expired) so the
	// shell drops back to the login screen.
	setContext('admin-unauthed', () => {
		authed = false;
	});

	onMount(async () => {
		try {
			authed = (await admin.me()).authenticated;
		} catch {
			authed = false;
		} finally {
			checking = false;
		}
	});

	async function login(e: Event) {
		e.preventDefault();
		loginError = '';
		try {
			await admin.login(username, password);
			password = '';
			authed = true;
		} catch (err) {
			loginError = err instanceof ApiError ? err.message : 'Login failed.';
		}
	}

	async function logout() {
		await admin.logout();
		authed = false;
	}
</script>

<svelte:head><title>Super Admin · type</title></svelte:head>

<header class="console-bar">
	<div class="left">
		<a class="brand" href="/admin">⌨ type</a>
		<span class="admin-tag">Super Admin</span>
	</div>
	<nav class="right">
		<a class="btn" href="/">← Player app</a>
		{#if authed}<button onclick={logout}>Log out</button>{/if}
	</nav>
</header>

{#if checking}
	<main class="centered"><p class="muted">Loading…</p></main>
{:else if !authed}
	<main class="centered">
		<form class="card login" onsubmit={login}>
			<h1>Admin sign in</h1>
			{#if loginError}<p class="err">{loginError}</p>{/if}
			<div class="field">
				<label class="label" for="u">Username</label>
				<input id="u" bind:value={username} autocomplete="username" />
			</div>
			<div class="field">
				<label class="label" for="p">Password</label>
				<input id="p" type="password" bind:value={password} autocomplete="current-password" />
			</div>
			<button class="primary" type="submit">Sign in</button>
		</form>
	</main>
{:else}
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
{/if}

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
	.admin-tag {
		font-size: 0.75rem;
		text-transform: uppercase;
		letter-spacing: 1px;
		color: var(--on-accent);
		background: var(--error);
		padding: 0.15rem 0.5rem;
		border-radius: 999px;
		font-weight: 600;
	}
	.console-bar .right {
		display: flex;
		align-items: center;
		gap: 1rem;
	}
	.centered {
		max-width: 960px;
		margin: 0 auto;
		padding: 3rem 1.25rem;
		display: flex;
		justify-content: center;
	}
	.login {
		width: 100%;
		max-width: 360px;
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
	}
	.login h1 {
		margin: 0 0 0.5rem;
		font-size: 1.3rem;
	}
	.login .err {
		color: var(--error);
		margin: 0 0 0.5rem;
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
		width: 100%;
		min-width: 0;
		margin: 0;
		max-width: 1000px;
	}
</style>
