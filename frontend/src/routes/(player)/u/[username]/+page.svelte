<script lang="ts">
	import Avatar from '$lib/components/Avatar.svelte';
	import StatusBadge from '$lib/components/StatusBadge.svelte';

	let { data } = $props();
	const p = $derived(data.profile);

	const joined = $derived(
		new Date(p.createdAt).toLocaleDateString(undefined, {
			year: 'numeric',
			month: 'long'
		})
	);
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
			<span class="muted">Played</span>
		</div>
	</div>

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
		grid-template-columns: repeat(2, minmax(0, 160px));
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
</style>
