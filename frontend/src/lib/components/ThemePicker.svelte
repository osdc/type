<script lang="ts">
	const themes = {
		midnight: 'Midnight',
		paper: 'Paper',
		ocean: 'Ocean',
		forest: 'Forest',
		rose: 'Rose',
		terminal: 'Terminal'
	};

	let theme = $state(document.documentElement.dataset.theme || 'midnight');

	$effect(() => {
		document.documentElement.dataset.theme = theme;
		localStorage.setItem('ui-theme', theme);
	});
</script>

<select bind:value={theme} aria-label="Site theme">
	{#each Object.entries(themes) as [value, label] (value)}
		<option {value}>{label}</option>
	{/each}
</select>

<style>
	select {
		padding: 0.3rem 0.5rem;
		font-size: 0.8rem;
	}
</style>
