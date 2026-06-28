<script lang="ts">
	import favicon from '$lib/assets/favicon.svg';
	import { invalidateAll, goto } from '$app/navigation';
	import './app.css';

	let { children, data } = $props();

	async function logout() {
		await fetch('/auth/github/logout', { method: 'POST', credentials: 'include' });
		await invalidateAll();
		await goto('/');
	}
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

<header class="topbar">
	<a class="brand" href="/">⌨ type</a>
	<nav>
		{#if data.player}
			<a href="/organizer">Organizer</a>
			<span class="user">
				{#if data.player.avatarUrl}
					<img src={data.player.avatarUrl} alt="" width="24" height="24" />
				{/if}
				{data.player.displayName}
			</span>
			<button onclick={logout}>Log out</button>
		{:else}
			<a class="btn" href="/auth/github/login">Sign in with GitHub</a>
		{/if}
	</nav>
</header>

<main>
	{@render children()}
</main>
