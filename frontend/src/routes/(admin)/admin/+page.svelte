<script lang="ts">
	import { onMount, getContext } from 'svelte';
	import { ApiError } from '$lib/api';
	import { admin } from '$lib/admin';
	import type { AdminStats } from '$lib/types';

	const onUnauthed = getContext<() => void>('admin-unauthed');

	let stats = $state<AdminStats | null>(null);
	let error = $state('');

	onMount(load);

	async function load() {
		try {
			stats = await admin.stats();
		} catch (e) {
			if (e instanceof ApiError && e.status === 401) onUnauthed();
			else error = 'Could not load stats.';
		}
	}
</script>

<h1>Dashboard</h1>
{#if error}<p class="err">{error}</p>{/if}

{#if stats}
	<h2>Players</h2>
	<div class="grid">
		<div class="card stat"><span class="num">{stats.players.total}</span><span class="muted">Total players</span></div>
		<div class="card stat"><span class="num">{stats.players.organizers}</span><span class="muted">Organizers</span></div>
		<div class="card stat"><span class="num">{stats.players.banned}</span><span class="muted">Banned</span></div>
		<div class="card stat"><span class="num">{stats.players.recentSignups}</span><span class="muted">New (7 days)</span></div>
	</div>

	<h2>Competitions</h2>
	<div class="grid">
		<div class="card stat"><span class="num">{stats.competitions.total}</span><span class="muted">Total</span></div>
		<div class="card stat"><span class="num accent">{stats.competitions.draft}</span><span class="muted">Draft</span></div>
		<div class="card stat"><span class="num correct">{stats.competitions.open}</span><span class="muted">Open</span></div>
		<div class="card stat"><span class="num err">{stats.competitions.closed}</span><span class="muted">Closed</span></div>
		<div class="card stat"><span class="num">{stats.competitions.finalized}</span><span class="muted">Finalized</span></div>
	</div>

	<h2>Activity</h2>
	<div class="grid">
		<div class="card stat"><span class="num">{stats.attempts}</span><span class="muted">Total attempts</span></div>
	</div>
{:else if !error}
	<p class="muted">Loading…</p>
{/if}

<style>
	h1 {
		margin: 0 0 1rem;
		font-size: 1.4rem;
	}
	h2 {
		margin: 1.5rem 0 0.75rem;
		font-size: 1rem;
		color: var(--muted);
		text-transform: uppercase;
		letter-spacing: 1px;
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
		gap: 1rem;
	}
	.stat {
		display: flex;
		flex-direction: column;
		gap: 0.3rem;
	}
	.stat .num {
		font-size: 1.8rem;
		font-weight: 700;
	}
	.num.accent {
		color: var(--accent);
	}
	.num.correct {
		color: var(--correct);
	}
	.num.err {
		color: var(--error);
	}
	.err {
		color: var(--error);
	}
</style>
