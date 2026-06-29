<script lang="ts">
	import { logout } from '$lib/session';
	import Avatar from './Avatar.svelte';
	import type { Player } from '$lib/types';

	let {
		player,
		canHost = false,
		showConsoleLink = true
	}: { player: Player; canHost?: boolean; showConsoleLink?: boolean } = $props();

	let open = $state(false);
	let root: HTMLDivElement;

	function toggle() {
		open = !open;
	}
	function close() {
		open = false;
	}
	function onWindowClick(e: MouseEvent) {
		if (open && root && !root.contains(e.target as Node)) close();
	}
	function onKeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') close();
	}
</script>

<svelte:window onclick={onWindowClick} onkeydown={onKeydown} />

<div class="usermenu" bind:this={root}>
	<button class="trigger" onclick={toggle} aria-haspopup="menu" aria-expanded={open}>
		<Avatar src={player.avatarUrl} name={player.displayName} size={28} />
		<span class="name">{player.displayName}</span>
		<span class="chevron" class:up={open}>▾</span>
	</button>

	{#if open}
		<div class="menu" role="menu">
			<div class="head">
				<strong>{player.displayName}</strong>
				<small class="muted">@{player.username}</small>
			</div>
			<a role="menuitem" href="/u/{player.username}" onclick={close}>View profile</a>
			<a role="menuitem" href="/settings" onclick={close}>Edit profile</a>
			{#if showConsoleLink && canHost}
				<a role="menuitem" href="/organizer" onclick={close}>Organizer console</a>
			{/if}
			<button role="menuitem" class="signout" onclick={() => { close(); logout(); }}>Log out</button>
		</div>
	{/if}
</div>

<style>
	.usermenu {
		position: relative;
	}
	.trigger {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		padding: 0.25rem 0.5rem 0.25rem 0.3rem;
		background: transparent;
		border-color: transparent;
	}
	.trigger:hover {
		border-color: var(--border);
		background: var(--surface-2);
	}
	.name {
		color: var(--text);
		font-size: 0.9rem;
	}
	.chevron {
		color: var(--muted);
		font-size: 0.7rem;
		transition: transform 0.12s ease;
	}
	.chevron.up {
		transform: rotate(180deg);
	}
	.menu {
		position: absolute;
		right: 0;
		top: calc(100% + 0.4rem);
		min-width: 200px;
		z-index: 40;
		display: flex;
		flex-direction: column;
		padding: 0.35rem;
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		box-shadow: 0 12px 40px rgba(0, 0, 0, 0.4);
	}
	.head {
		display: flex;
		flex-direction: column;
		gap: 0.1rem;
		padding: 0.4rem 0.6rem 0.5rem;
		border-bottom: 1px solid var(--border);
		margin-bottom: 0.3rem;
	}
	.menu a,
	.menu button {
		text-align: left;
		padding: 0.45rem 0.6rem;
		border-radius: calc(var(--radius) - 4px);
		color: var(--text);
		background: transparent;
		border: none;
		font: inherit;
	}
	.menu a:hover,
	.menu button:hover {
		background: var(--surface-2);
		text-decoration: none;
	}
	.signout {
		color: var(--error);
		cursor: pointer;
	}
</style>
