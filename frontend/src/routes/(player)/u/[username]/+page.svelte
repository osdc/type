<script lang="ts">
	import Avatar from '$lib/components/Avatar.svelte';
	import StatusBadge from '$lib/components/StatusBadge.svelte';
	import type { PracticeRun } from '$lib/types';

	let { data } = $props();
	const p = $derived(data.profile);
	const stats = $derived(data.stats);

	const joined = $derived(
		new Date(p.createdAt).toLocaleDateString(undefined, {
			year: 'numeric',
			month: 'long'
		})
	);

	function length(run: PracticeRun) {
		return run.lengthType === 'time' ? `${run.lengthValue}s` : `${run.lengthValue} words`;
	}
	function date(value: string) {
		return new Date(value).toLocaleDateString(undefined, {
			month: 'short',
			day: 'numeric',
			year: 'numeric'
		});
	}
</script>

<svelte:head><title>{p.displayName} (@{p.username}) · type</title></svelte:head>

<section class="profile">
	<div class="card head">
		<Avatar src={p.avatarUrl} name={p.displayName} size={88} />
		<div class="ident">
			<div class="name-row">
				<h1>{p.displayName}</h1>
				{#if p.isOrganizer}<span class="badge finalized">Organizer</span>{/if}
			</div>
			<p class="handle muted">@{p.username}</p>
			<p class="joined muted">Joined {joined}</p>
		</div>
	</div>

	<div class="stats">
		<div class="card stat">
			<span class="num">{data.competitionsHosted}</span>
			<span class="muted">Hosted</span>
		</div>
		<div class="card stat">
			<span class="num">{data.competitionsPlayed}</span>
			<span class="muted">Public competitions</span>
		</div>
		<div class="card stat">
			<span class="num">{stats.totalRuns}</span>
			<span class="muted">Completed runs</span>
		</div>
		<div class="card stat">
			<span class="num">{stats.avgWpm.toFixed(1)}</span>
			<span class="muted">Average WPM</span>
		</div>
		<div class="card stat">
			<span class="num">{stats.bestWpm.toFixed(1)}</span>
			<span class="muted">Best WPM</span>
		</div>
		<div class="card stat">
			<span class="num">{Math.round(stats.avgAccuracy * 100)}%</span>
			<span class="muted">Average accuracy</span>
		</div>
	</div>

	{#if data.practice.bests.length > 0}
		<section class="results">
			<h2>Practice bests</h2>
			<div class="stats">
				{#each data.practice.bests as best (best.id)}
					<a class="card stat" href="/r/{best.id}">
						<span class="num">{Math.round(best.wpm)}</span>
						<span class="muted">wpm · {length(best)}</span>
					</a>
				{/each}
			</div>
			<h2>Recent practice</h2>
			<div class="result-list">
				{#each data.practice.recent as run (run.id)}
					<a class="card result-row two" href="/r/{run.id}">
						<div class="result-name">
							<strong>{length(run)}</strong>
							<span class="muted">{date(run.createdAt)}</span>
						</div>
						<div><strong>{Math.round(run.wpm)}</strong><span>WPM</span></div>
						<div><strong>{Math.round(run.accuracy * 100)}%</strong><span>accuracy</span></div>
					</a>
				{/each}
			</div>
		</section>
	{/if}

	{#if data.recentAttempts.length > 0}
		<section class="results">
			<h2>Recent public results</h2>
			<div class="result-list">
				{#each data.recentAttempts as attempt (attempt.committedAt + attempt.competitionName)}
					<a class="card result-row" href="/c/{attempt.joinCode}">
						<div class="result-name">
							<strong>{attempt.competitionName}</strong>
							<span class="muted">{date(attempt.committedAt)}</span>
						</div>
						<div><strong>{attempt.wpm.toFixed(1)}</strong><span>WPM</span></div>
						<div><strong>{Math.round(attempt.accuracy * 100)}%</strong><span>accuracy</span></div>
						<div><strong>{attempt.score.toFixed(1)}</strong><span>score</span></div>
					</a>
				{/each}
			</div>
		</section>
	{/if}

	{#if data.competitions.length > 0}
		<h2>Public competitions</h2>
		<ul class="grid">
			{#each data.competitions as c (c.id)}
				<li class="card comp">
					<div class="comp-head">
						<h3>{c.name}</h3>
						<StatusBadge value={c.status} />
					</div>
					<p class="muted meta">
						{c.mode} · {c.playerCount} player{c.playerCount === 1 ? '' : 's'}
					</p>
					<a class="btn" href="/c/{c.joinCode}">View</a>
				</li>
			{/each}
		</ul>
	{/if}
</section>

<style>
	.profile {
		display: flex;
		flex-direction: column;
		gap: 1.5rem;
	}
	.head {
		display: flex;
		align-items: center;
		gap: 1.5rem;
	}
	.ident {
		display: flex;
		flex-direction: column;
		gap: 0.25rem;
	}
	.name-row {
		display: flex;
		align-items: center;
		gap: 0.75rem;
	}
	.name-row h1 {
		margin: 0;
		font-size: 1.5rem;
	}
	.handle {
		margin: 0;
	}
	.joined {
		margin: 0;
		font-size: 0.85rem;
	}
	.stats {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(130px, 1fr));
		gap: 1rem;
	}
	.stat {
		display: flex;
		flex-direction: column;
		gap: 0.25rem;
		align-items: flex-start;
	}
	.stat .num {
		font-size: 1.6rem;
		font-weight: 700;
		color: var(--accent);
	}
	h2 {
		margin: 0;
		font-size: 1.1rem;
	}
	.results {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
	}
	.result-list {
		display: grid;
		gap: 0.5rem;
	}
	.result-row {
		display: grid;
		grid-template-columns: minmax(180px, 1fr) repeat(3, minmax(72px, auto));
		align-items: center;
		gap: 1rem;
		padding: 0.85rem 1rem;
		color: var(--text);
	}
	.result-row.two {
		grid-template-columns: minmax(180px, 1fr) repeat(2, minmax(72px, auto));
	}
	.stat:hover {
		text-decoration: none;
	}
	.result-row:hover {
		text-decoration: none;
	}
	.result-row > div:not(.result-name) {
		display: flex;
		flex-direction: column;
		align-items: flex-end;
	}
	.result-row > div:not(.result-name) strong {
		color: var(--accent);
	}
	.result-row > div:not(.result-name) span {
		color: var(--muted);
		font-size: 0.75rem;
	}
	.result-name {
		display: flex;
		flex-direction: column;
		gap: 0.2rem;
	}
	.result-name span {
		font-size: 0.8rem;
	}
	.grid {
		list-style: none;
		padding: 0;
		margin: 0;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
		gap: 1rem;
	}
	.comp {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
		align-items: flex-start;
	}
	.comp-head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		width: 100%;
		gap: 0.5rem;
	}
	.comp-head h3 {
		margin: 0;
		font-size: 1rem;
	}
	.meta {
		margin: 0;
		font-size: 0.85rem;
	}
	@media (max-width: 620px) {
		.head {
			align-items: flex-start;
		}
		.result-row {
			grid-template-columns: repeat(3, 1fr);
			gap: 0.6rem;
		}
		.result-name {
			grid-column: 1 / -1;
		}
		.result-row > div:not(.result-name) {
			align-items: flex-start;
		}
	}
</style>
