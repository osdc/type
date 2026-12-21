<script lang="ts">
	import Avatar from '$lib/components/Avatar.svelte';

	let { data } = $props();
	const run = $derived(data.run);
	const length = $derived(run.lengthType === 'time' ? `${run.lengthValue}s` : `${run.lengthValue} words`);
	const when = $derived(new Date(run.createdAt).toLocaleDateString(undefined, { dateStyle: 'medium' }));
</script>

<svelte:head><title>{Math.round(run.wpm)} wpm by {run.player.displayName} · type</title></svelte:head>

<section class="card share">
	<a class="who" href="/u/{run.player.username}">
		<Avatar src={run.player.avatarUrl} name={run.player.displayName} size={48} />
		<span><strong>{run.player.displayName}</strong><span class="muted">@{run.player.username}</span></span>
	</a>
	<div class="metrics">
		<div><span class="big">{Math.round(run.wpm)}</span><span class="lbl">wpm</span></div>
		<div><span class="big">{Math.round(run.accuracy * 100)}%</span><span class="lbl">accuracy</span></div>
		<div><span class="big">{length}</span><span class="lbl">test</span></div>
	</div>
	<p class="muted">Practice run · {when}{run.verdict !== 'accepted' ? ` · ${run.verdict}` : ''}</p>
	<a class="btn primary" href="/">Beat it →</a>
</section>

<style>
	.share {
		max-width: 560px;
		margin: 2rem auto;
		display: flex;
		flex-direction: column;
		gap: 1.25rem;
	}
	.who {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		color: var(--text);
	}
	.who span {
		display: flex;
		flex-direction: column;
	}
	.metrics {
		display: flex;
		flex-wrap: wrap;
		gap: 2.5rem;
	}
	.big {
		display: block;
		font-size: 2.6rem;
		color: var(--accent);
		font-variant-numeric: tabular-nums;
	}
	.lbl {
		color: var(--muted);
		font-size: 0.85rem;
	}
	.share p {
		margin: 0;
	}
	.share .btn {
		align-self: flex-start;
	}
</style>
