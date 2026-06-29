<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { competitions } from '$lib/competitions';
	import { ApiError } from '$lib/api';
	import type { FingerprintReport } from '$lib/types';

	let { data } = $props();
	let error = $state('');
	let busy = $state('');
	let fingerprints = $state<Record<string, FingerprintReport>>({});

	async function decide(attemptId: string, action: 'accept' | 'reject') {
		busy = attemptId;
		error = '';
		try {
			await competitions.reviewAttempt(data.id, attemptId, action);
			await invalidateAll();
		} catch (e) {
			error = e instanceof ApiError ? e.message || e.code : 'Failed';
		} finally {
			busy = '';
		}
	}

	async function loadFingerprint(playerId: string) {
		try {
			fingerprints[playerId] = await competitions.fingerprint(data.id, playerId);
		} catch (e) {
			error = e instanceof ApiError ? e.message || e.code : 'Failed';
		}
	}
</script>

<a href="/organizer/{data.id}" class="back">← Back to competition</a>
<h1>Review — {data.competition.name}</h1>
{#if error}<p class="err">{error}</p>{/if}

<section>
	<h2>Flagged runs ({data.flagged.length})</h2>
	{#if data.flagged.length === 0}
		<p class="muted">No flagged runs. ✅</p>
	{:else}
		<table>
			<thead>
				<tr><th>Player</th><th>WPM</th><th>Acc</th><th>Score</th><th>Suspicion</th><th>Top-N</th><th>Fingerprint</th><th></th></tr>
			</thead>
			<tbody>
				{#each data.flagged as f (f.attemptId)}
					<tr>
						<td>{f.name}</td>
						<td>{f.wpm}</td>
						<td>{Math.round(f.accuracy * 100)}%</td>
						<td>{f.score}</td>
						<td>{f.anticheatScore}</td>
						<td>{#if f.inTopN}<span class="hold">held</span>{:else}—{/if}</td>
						<td>
							{#if fingerprints[f.playerId]}
								<span class:susp={fingerprints[f.playerId].suspicious}>
									sim {fingerprints[f.playerId].maxSimilarity}
									{fingerprints[f.playerId].suspicious ? '⚠' : ''}
								</span>
							{:else}
								<button class="link" onclick={() => loadFingerprint(f.playerId)}>check</button>
							{/if}
						</td>
						<td class="actions">
							<button disabled={busy === f.attemptId} onclick={() => decide(f.attemptId, 'accept')}>Accept</button>
							<button class="danger" disabled={busy === f.attemptId} onclick={() => decide(f.attemptId, 'reject')}>Reject</button>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	{/if}
</section>

<section>
	<h2>Abandon abuse ({data.abandonAbuse.length})</h2>
	{#if data.abandonAbuse.length === 0}
		<p class="muted">None.</p>
	{:else}
		<ul>
			{#each data.abandonAbuse as a (a.id)}
				<li>{a.display_name}: {a.abandons} abandons (cap {a.abandon_refund_cap})</li>
			{/each}
		</ul>
	{/if}
</section>

<style>
	.back {
		display: inline-block;
		margin-bottom: 1rem;
	}
	section {
		margin: 2rem 0;
	}
	table {
		width: 100%;
		border-collapse: collapse;
	}
	th,
	td {
		text-align: left;
		padding: 0.5rem;
		border-bottom: 1px solid var(--border);
	}
	th {
		color: var(--muted);
		font-weight: 500;
	}
	.actions {
		display: flex;
		gap: 0.5rem;
	}
	.danger {
		border-color: var(--error);
		color: var(--error);
	}
	.hold {
		color: var(--accent);
	}
	.susp {
		color: var(--error);
	}
	.link {
		background: none;
		border: none;
		color: var(--accent);
		padding: 0;
		text-decoration: underline;
	}
	.err {
		color: var(--error);
	}
</style>
