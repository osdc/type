<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import Avatar from '$lib/components/Avatar.svelte';

	let { data } = $props();
</script>

<a href="/c/{data.code}" class="back">← Back to competition</a>

<div class="head">
	<h1>{data.competition.name} — Leaderboard</h1>
	<button onclick={() => invalidateAll()}>Refresh</button>
</div>
<p class="muted">
	{data.competition.scoring === 'best_of_n' ? 'Best of' : 'Average of'}
	{data.competition.attempts} · {data.competition.status}
</p>

{#if data.entries.length === 0}
	<p class="muted">No qualifying runs yet.</p>
{:else}
	<table>
		<thead>
			<tr><th>#</th><th>Player</th><th>Score</th><th>Accuracy</th><th>Attempts</th></tr>
		</thead>
		<tbody>
			{#each data.entries as e (e.playerId)}
				<tr>
					<td class="rank">{e.rank}</td>
					<td class="player">
						<a href="/u/{e.username}">
							<Avatar src={e.avatarUrl} name={e.name} size={22} />
							<span>{e.name}</span>
						</a>
					</td>
					<td class="score">{e.score}</td>
					<td>{Math.round(e.accuracy * 100)}%</td>
					<td>{e.attempts}</td>
				</tr>
			{/each}
		</tbody>
	</table>
{/if}

<style>
	.back {
		display: inline-block;
		margin-bottom: 1rem;
	}
	.head {
		display: flex;
		justify-content: space-between;
		align-items: center;
	}
	table {
		width: 100%;
		border-collapse: collapse;
		margin-top: 1rem;
	}
	th,
	td {
		text-align: left;
		padding: 0.6rem 0.5rem;
		border-bottom: 1px solid var(--border);
	}
	th {
		color: var(--muted);
		font-weight: 500;
	}
	.rank {
		width: 3rem;
		color: var(--muted);
	}
	.player a {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		color: var(--text);
	}
	.player a:hover {
		color: var(--accent);
		text-decoration: none;
	}
	.score {
		color: var(--accent);
		font-weight: 600;
	}
</style>
