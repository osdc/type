<script lang="ts">
	import favicon from '$lib/assets/favicon.svg';
	import './app.css';

	// Root layout is intentionally chrome-less: the player shell and the organizer
	// console each provide their own header so it's always clear which app you're in.
	let { children } = $props();
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

{@render children()}
