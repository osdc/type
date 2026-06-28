<script lang="ts">
	import { goto, invalidateAll } from '$app/navigation';
	import { competitions } from '$lib/competitions';
	import { ApiError } from '$lib/api';
	import type { CompetitionStatus } from '$lib/types';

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

	async function transition(to: CompetitionStatus) {
		error = '';
		busy = true;
		try {
			await competitions.transition(c.id, to);
			await invalidateAll();
		} catch (e) {
			error = e instanceof ApiError ? e.message || e.code : 'Failed';
		} finally {
			busy = false;
		}
	}

	async function remove() {
		if (!confirm('Delete this draft competition?')) return;
		busy = true;
		try {
			await competitions.remove(c.id);
			await goto('/organizer');
		} catch (e) {
			error = e instanceof ApiError ? e.message || e.code : 'Failed';
			busy = false;
		}
	}

	const transitionLabel: Record<string, string> = {
		open: 'Open competition',
		closed: 'Close competition',
		finalized: 'Finalize results'
	};
</script>

<a href="/organizer" class="back">← All competitions</a>

<div class="head">
	<h1>{c.name}</h1>
	<span class="status status-{c.status}">{c.status}</span>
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
			<dt>Timing</dt>
			<dd>
				{#if c.timing.type === 'window'}
					window: {c.timing.opensAt} → {c.timing.closesAt}
				{:else}
					scheduled: {c.timing.startsAt} for {(c.timing.durationMs ?? 0) / 60000} min
				{/if}
			</dd>
		</dl>
	</div>
</div>

<div class="card lifecycle">
	<h2>Lifecycle</h2>
	<div class="actions">
		{#if next}
			<button class="primary" disabled={busy} onclick={() => transition(next!)}>
				{transitionLabel[next]}
			</button>
		{:else}
			<span class="muted">Results are locked.</span>
		{/if}
		{#if c.status === 'draft'}
			<button disabled={busy} onclick={remove}>Delete</button>
		{/if}
		{#if c.status !== 'draft'}
			<a class="btn" href="/c/{c.joinCode}/leaderboard">Leaderboard</a>
			<a class="btn" href="/organizer/{c.id}/review">Review flagged</a>
		{/if}
	</div>
</div>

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
	.status {
		text-transform: capitalize;
	}
	.status-open {
		color: var(--correct);
	}
	.status-finalized {
		color: var(--accent);
	}
	.err {
		color: var(--error);
	}
</style>
