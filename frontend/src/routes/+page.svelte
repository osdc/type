<script lang="ts">
	let { data } = $props();
</script>

<section class="hero">
	<h1>Speed Typing Competitions</h1>
	<p class="muted">
		Freshly generated prompts every run. The server owns the prompt, the clock, and the score.
	</p>

	{#if data.player}
		<p>
			Signed in as <strong>{data.player.displayName}</strong>. Have a join code? Enter it to
			compete, or open the <a href="/organizer">organizer console</a> to run an event.
		</p>
	{:else}
		<p>
			<a class="btn primary" href="/auth/github/login">Sign in with GitHub</a> to join or host a
			competition.
		</p>
	{/if}
</section>

<style>
	.hero {
		text-align: center;
		padding: 3rem 0;
	}
	.hero h1 {
		font-size: 2.2rem;
		margin-bottom: 0.5rem;
	}
</style>
