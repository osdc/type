<script lang="ts">
	import StatusBadge from '$lib/components/StatusBadge.svelte';

	let { data } = $props();
	const mine = $derived(data.mine);
</script>

<h1>My competitions</h1>
<p class="muted">Competitions you've joined.</p>

{#if mine.length === 0}
	<div class="card empty">
		<p class="muted">You haven't joined any competitions yet.</p>
		<p><a class="btn" href="/discover">Discover competitions</a> <a class="btn" href="/join">Join by code</a></p>
	</div>
{:else}
	<ul class="grid">
		{#each mine as m (m.competition.id)}
			<li class="card comp">
				<div class="comp-head">
					<h3>{m.competition.name}</h3>
					<StatusBadge value={m.competition.status} />
				</div>
				<p class="muted meta">
					{m.competition.mode} · {m.creditsLeft} credit{m.creditsLeft === 1 ? '' : 's'} left
				</p>
				<div class="actions">
					<a
						class="btn primary"
						href={m.competition.mode === 'heat'
							? `/c/${m.competition.joinCode}/heat`
							: `/c/${m.competition.joinCode}`}
					>
						{m.competition.status === 'open' && m.creditsLeft > 0 ? 'Play' : 'Open'}
					</a>
					<a class="btn" href="/c/{m.competition.joinCode}/leaderboard">Leaderboard</a>
				</div>
			</li>
		{/each}
	</ul>
{/if}

<style>
	.grid {
		list-style: none;
		padding: 0;
		margin: 1rem 0 0;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
		gap: 1rem;
	}
	.comp {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
	}
	.comp-head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.5rem;
	}
	.comp-head h3 {
		margin: 0;
		font-size: 1.1rem;
	}
	.meta {
		margin: 0;
		font-size: 0.85rem;
	}
	.actions {
		display: flex;
		gap: 0.5rem;
		margin-top: auto;
	}
	.empty {
		text-align: center;
	}
</style>
