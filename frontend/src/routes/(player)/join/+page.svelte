<script lang="ts">
	import { goto } from '$app/navigation';

	let code = $state('');
	let error = $state('');

	function submit(e: SubmitEvent) {
		e.preventDefault();
		const c = code.trim().toUpperCase();
		if (!c) {
			error = 'Enter a join code.';
			return;
		}
		goto(`/c/${c}`);
	}
</script>

<a href="/discover" class="back">← Discover</a>

<section class="wrap">
	<h1>Join a competition</h1>
	<p class="muted">Enter the join code your organizer shared with you.</p>

	<form onsubmit={submit} class="card">
		<div class="field">
			<label class="label" for="join-code">Join code</label>
			<input
				id="join-code"
				bind:value={code}
				placeholder="e.g. AB12CD"
				autocomplete="off"
				autocapitalize="characters"
			/>
			{#if error}<span class="field-error">{error}</span>{/if}
		</div>
		<button class="primary" type="submit">Continue</button>
	</form>
</section>

<style>
	.back {
		display: inline-block;
		margin-bottom: 1rem;
	}
	.wrap {
		max-width: 420px;
	}
	.wrap h1 {
		margin-bottom: 0.25rem;
	}
	.card {
		margin-top: 1rem;
	}
	input {
		text-transform: uppercase;
		letter-spacing: 2px;
	}
</style>
