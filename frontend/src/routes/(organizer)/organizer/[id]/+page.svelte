<script lang="ts">
	import { goto, invalidateAll } from '$app/navigation';
	import { competitions } from '$lib/competitions';
	import { ApiError } from '$lib/api';
	import StatusBadge from '$lib/components/StatusBadge.svelte';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import type { CompetitionStatus, Visibility } from '$lib/types';

	let { data } = $props();
	let c = $derived(data.competition);
	let error = $state('');
	let busy = $state(false);

	// The next forward transition offered, based on current status.
	const nextStatus: Partial<Record<CompetitionStatus, CompetitionStatus>> = {
		draft: 'open',
		open: 'closed',
		closed: 'finalized'
	};
	let next = $derived(nextStatus[c.status]);

	const transitionLabel: Record<string, string> = {
		open: 'Open competition',
		closed: 'Close competition',
		finalized: 'Finalize results'
	};
	const confirmCopy: Record<string, { title: string; message: string; danger?: boolean }> = {
		open: {
			title: 'Open competition?',
			message: 'Players will be able to join and play immediately.'
		},
		closed: {
			title: 'Close competition?',
			message: 'No new runs will be accepted. You can still finalize results afterwards.'
		},
		finalized: {
			title: 'Finalize results?',
			message: 'This locks the leaderboard permanently and cannot be undone.',
			danger: true
		}
	};

	// Confirmation dialog state. `pending` holds the action awaiting confirmation.
	type Pending =
		| { kind: 'transition'; to: CompetitionStatus }
		| { kind: 'delete' }
		| { kind: 'visibility'; to: Visibility };
	let pending = $state<Pending | null>(null);

	const dialog = $derived.by(() => {
		if (!pending) return null;
		if (pending.kind === 'transition') {
			const copy = confirmCopy[pending.to];
			return { ...copy, confirmLabel: transitionLabel[pending.to] };
		}
		if (pending.kind === 'delete') {
			return {
				title: 'Delete draft?',
				message: 'This draft competition will be permanently removed.',
				danger: true,
				confirmLabel: 'Delete'
			};
		}
		const toPublic = pending.to === 'public';
		return {
			title: toPublic ? 'Make public?' : 'Make unlisted?',
			message: toPublic
				? 'This competition will appear in the public Discover feed.'
				: 'This competition will be removed from Discover and reachable by join code only.',
			confirmLabel: toPublic ? 'Publish' : 'Unlist'
		};
	});

	async function runPending() {
		if (!pending) return;
		const action = pending;
		error = '';
		busy = true;
		try {
			if (action.kind === 'transition') {
				await competitions.transition(c.id, action.to);
				await invalidateAll();
			} else if (action.kind === 'visibility') {
				await competitions.setVisibility(c.id, action.to);
				await invalidateAll();
			} else {
				await competitions.remove(c.id);
				await goto('/organizer');
				return;
			}
			pending = null;
		} catch (e) {
			error = e instanceof ApiError ? e.message || e.code : 'Failed';
			pending = null;
		} finally {
			busy = false;
		}
	}

	function fmt(iso: string | null | undefined): string {
		if (!iso) return '—';
		const d = new Date(iso);
		if (Number.isNaN(d.getTime())) return iso;
		return d.toLocaleString(undefined, {
			month: 'short',
			day: 'numeric',
			hour: '2-digit',
			minute: '2-digit'
		});
	}
</script>

<a href="/organizer" class="back">← All competitions</a>

<div class="head">
	<h1>{c.name}</h1>
	<StatusBadge value={c.status} />
	<StatusBadge value={c.visibility} />
</div>

{#if error}<p class="err">{error}</p>{/if}

<div class="grid">
	<div class="card">
		<h2>Join code</h2>
		<code class="joincode">{c.joinCode}</code>
		<p class="muted">Players enter this code to enroll.</p>
		<p><a href="/c/{c.joinCode}">Player view →</a></p>
	</div>

	<div class="card">
		<h2>Configuration</h2>
		<dl>
			<dt>Mode</dt><dd>{c.mode}</dd>
			<dt>Scoring</dt><dd>{c.scoring} (N={c.attempts})</dd>
			<dt>Qualify after</dt><dd>{c.minAttemptsToQualify} attempt(s)</dd>
			<dt>Prompt</dt>
			<dd>{c.promptConfig.language}, {c.promptConfig.length.value} {c.promptConfig.length.type}</dd>
			<dt>Accuracy floor</dt><dd>{c.accuracyFloor}</dd>
			<dt>Abandon refund cap</dt><dd>{c.abandonRefundCap}</dd>
			<dt>Schedule</dt>
			<dd>
				{#if c.timing.type === 'window'}
					Opens {fmt(c.timing.opensAt)} · Closes {fmt(c.timing.closesAt)}
				{:else}
					Starts {fmt(c.timing.startsAt)} · {(c.timing.durationMs ?? 0) / 60000} min
				{/if}
			</dd>
		</dl>
	</div>
</div>

<div class="card lifecycle">
	<h2>Visibility</h2>
	<div class="actions">
		<p class="muted vis-copy">
			{#if c.visibility === 'public'}
				Listed in the public Discover feed.
			{:else}
				Reachable by join code only — not listed publicly.
			{/if}
		</p>
		{#if c.visibility === 'public'}
			<button disabled={busy} onclick={() => (pending = { kind: 'visibility', to: 'unlisted' })}>
				Make unlisted
			</button>
		{:else}
			<button disabled={busy} onclick={() => (pending = { kind: 'visibility', to: 'public' })}>
				Make public
			</button>
		{/if}
	</div>
</div>

<div class="card lifecycle">
	<h2>Lifecycle</h2>
	<div class="actions">
		{#if next}
			<button class="primary" disabled={busy} onclick={() => (pending = { kind: 'transition', to: next! })}>
				{transitionLabel[next]}
			</button>
		{:else}
			<span class="muted">Results are locked.</span>
		{/if}
		{#if c.status === 'draft'}
			<button disabled={busy} onclick={() => (pending = { kind: 'delete' })}>Delete</button>
		{/if}
		{#if c.status !== 'draft'}
			<a class="btn" href="/c/{c.joinCode}/leaderboard">Leaderboard</a>
			<a class="btn" href="/organizer/{c.id}/review">Review flagged</a>
		{/if}
	</div>
</div>

{#if dialog}
	<ConfirmDialog
		open={true}
		title={dialog.title}
		message={dialog.message}
		confirmLabel={dialog.confirmLabel}
		danger={dialog.danger}
		{busy}
		onconfirm={runPending}
		oncancel={() => (pending = null)}
	/>
{/if}

<style>
	.back {
		display: inline-block;
		margin-bottom: 1rem;
	}
	.head {
		display: flex;
		align-items: center;
		gap: 1rem;
		margin-bottom: 1.5rem;
	}
	.grid {
		display: grid;
		grid-template-columns: 1fr 2fr;
		gap: 1rem;
		margin-bottom: 1rem;
	}
	.joincode {
		font-size: 1.6rem;
		letter-spacing: 2px;
		color: var(--accent);
	}
	dl {
		display: grid;
		grid-template-columns: max-content 1fr;
		gap: 0.4rem 1rem;
		margin: 0;
	}
	dt {
		color: var(--muted);
	}
	dd {
		margin: 0;
	}
	.actions {
		display: flex;
		gap: 0.75rem;
		align-items: center;
		flex-wrap: wrap;
	}
	.vis-copy {
		margin: 0;
		flex: 1;
		min-width: 12rem;
	}
	.err {
		color: var(--error);
	}
</style>
