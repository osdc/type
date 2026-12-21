<script lang="ts">
	import StatusBadge from '$lib/components/StatusBadge.svelte';

	let { data } = $props();
	const feed = $derived(data.feed);
</script>

<section class="hero">
	<h1>Speed Typing Competitions</h1>
	<p class="actions">
		<a class="btn primary" href="/practice">Take a typing test</a>
		{#if !data.player}
			<a class="btn" href="/auth/github/login">Sign in with GitHub</a>
		{/if}
	</p>
	{#if !data.player}
		<p class="muted">No account needed to practise. Sign in to join or host a competition.</p>
	{/if}
</section>

<section class="discover">
	<div class="section-head">
		<h2>Discover</h2>
		<a class="muted" href="/join">Have a code? Join directly →</a>
	</div>

	{#if feed.length === 0}
		<div class="card empty">
			<p class="muted">No public competitions right now.</p>
			{#if data.canHost}
				<p class="muted">
					Hosting an event? <a href="/organizer/new">Create one</a> and set it to public.
				</p>
			{/if}
		</div>
	{:else}
		<ul class="grid">
			{#each feed as c (c.id)}
				<li class="card comp">
					<div class="comp-head">
						<h3>{c.name}</h3>
						<StatusBadge value={c.status} />
					</div>
					<p class="muted meta">
						{c.mode} · {c.playerCount} player{c.playerCount === 1 ? '' : 's'} · by {c.organizerName}
					</p>
					<a class="btn primary" href="/c/{c.joinCode}">
						{c.status === 'open' ? 'Join & play' : 'View'}
					</a>
				</li>
			{/each}
		</ul>
	{/if}
</section>

<style>
	.hero {
		text-align: center;
		padding: 2.5rem 0 1.5rem;
	}
	.hero h1 {
		font-size: 2.2rem;
		margin-bottom: 0.5rem;
	}
	.actions {
		display: flex;
		justify-content: center;
		gap: 0.75rem;
	}
	.section-head {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
		margin: 1.5rem 0 1rem;
	}
	.grid {
		list-style: none;
		padding: 0;
		margin: 0;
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
	.comp .btn {
		margin-top: auto;
		align-self: flex-start;
	}
	.empty {
		text-align: center;
	}
</style>
