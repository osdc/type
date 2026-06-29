<script lang="ts">
	import { onMount, getContext } from 'svelte';
	import { ApiError } from '$lib/api';
	import { admin } from '$lib/admin';
	import StatusBadge from '$lib/components/StatusBadge.svelte';
	import Select from '$lib/components/Select.svelte';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import type { AdminCompetition, CompetitionStatus, Visibility } from '$lib/types';

	const onUnauthed = getContext<() => void>('admin-unauthed');

	let comps = $state<AdminCompetition[]>([]);
	let q = $state('');
	let statusFilter = $state('');
	let loading = $state(true);
	let error = $state('');
	let notice = $state('');

	let confirmOpen = $state(false);
	let toDelete = $state<AdminCompetition | null>(null);
	let busy = $state(false);

	const statusOptions = [
		{ value: '', label: 'All statuses' },
		{ value: 'draft', label: 'Draft' },
		{ value: 'open', label: 'Open' },
		{ value: 'closed', label: 'Closed' },
		{ value: 'finalized', label: 'Finalized' }
	];

	// Forward-only lifecycle: the single next status, or null at the end.
	const nextStatus: Record<string, CompetitionStatus | null> = {
		draft: 'open',
		open: 'closed',
		closed: 'finalized',
		finalized: null
	};

	onMount(load);

	let searchTimer: ReturnType<typeof setTimeout>;
	function onSearch() {
		clearTimeout(searchTimer);
		searchTimer = setTimeout(load, 250);
	}

	async function load() {
		loading = true;
		error = '';
		try {
			comps = await admin.competitions({ q: q.trim() || undefined, status: statusFilter || undefined });
		} catch (e) {
			if (e instanceof ApiError && e.status === 401) onUnauthed();
			else error = 'Could not load competitions.';
		} finally {
			loading = false;
		}
	}

	function flash(msg: string) {
		notice = msg;
		setTimeout(() => (notice = ''), 2500);
	}

	function apply(c: AdminCompetition) {
		comps = comps.map((x) => (x.id === c.id ? c : x));
	}

	async function advance(c: AdminCompetition) {
		const to = nextStatus[c.status];
		if (!to) return;
		try {
			apply(await admin.transition(c.id, to));
			flash(`Moved to ${to}.`);
		} catch {
			error = 'Could not transition.';
		}
	}

	async function toggleVisibility(c: AdminCompetition) {
		const to: Visibility = c.visibility === 'public' ? 'unlisted' : 'public';
		try {
			apply(await admin.setVisibility(c.id, to));
			flash(`Now ${to}.`);
		} catch {
			error = 'Could not change visibility.';
		}
	}

	function askDelete(c: AdminCompetition) {
		toDelete = c;
		confirmOpen = true;
	}

	async function confirmDelete() {
		if (!toDelete) return;
		busy = true;
		try {
			await admin.deleteCompetition(toDelete.id);
			comps = comps.filter((x) => x.id !== toDelete!.id);
			confirmOpen = false;
			flash('Competition deleted.');
		} catch {
			error = 'Could not delete.';
		} finally {
			busy = false;
		}
	}
</script>

<div class="head">
	<h1>Competitions</h1>
	<div class="filters">
		<input class="search" placeholder="Search name or organizer…" bind:value={q} oninput={onSearch} />
		<div class="sel"><Select bind:value={statusFilter} options={statusOptions} onchange={load} /></div>
	</div>
</div>

{#if notice}<p class="notice">{notice}</p>{/if}
{#if error}<p class="err">{error}</p>{/if}

{#if loading}
	<p class="muted">Loading…</p>
{:else}
	<div class="rows">
		{#each comps as c (c.id)}
			<div class="row">
				<div class="info">
					<div class="title-row">
						<span class="name">{c.name}</span>
						<StatusBadge value={c.status} />
						<StatusBadge value={c.visibility} />
					</div>
					<small class="muted">by {c.organizerName} · {c.playerCount} players · {c.joinCode}</small>
				</div>
				<div class="actions">
					{#if nextStatus[c.status]}
						<button onclick={() => advance(c)}>→ {nextStatus[c.status]}</button>
					{/if}
					<button onclick={() => toggleVisibility(c)}>
						{c.visibility === 'public' ? 'Unlist' : 'Publish'}
					</button>
					<button class="danger" onclick={() => askDelete(c)}>Delete</button>
				</div>
			</div>
		{:else}
			<p class="muted">No competitions found.</p>
		{/each}
	</div>
{/if}

<ConfirmDialog
	bind:open={confirmOpen}
	title="Delete competition?"
	message={toDelete ? `Permanently delete “${toDelete.name}”? This cannot be undone.` : ''}
	confirmLabel="Delete"
	danger
	{busy}
	onconfirm={confirmDelete}
/>

<style>
	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		margin-bottom: 1rem;
		flex-wrap: wrap;
	}
	.head h1 {
		margin: 0;
		font-size: 1.4rem;
	}
	.filters {
		display: flex;
		gap: 0.5rem;
		align-items: center;
	}
	.search {
		min-width: 220px;
	}
	.sel {
		width: 160px;
	}
	.rows {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
	}
	.row {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.7rem 0.85rem;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface);
		flex-wrap: wrap;
	}
	.info {
		display: flex;
		flex-direction: column;
		gap: 0.25rem;
		min-width: 0;
	}
	.title-row {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		flex-wrap: wrap;
	}
	.name {
		font-weight: 600;
	}
	.actions {
		display: flex;
		gap: 0.4rem;
		flex-wrap: wrap;
	}
	.notice {
		color: var(--correct);
	}
	.err {
		color: var(--error);
	}
</style>
