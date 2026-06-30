<script lang="ts">
	// Avatar renders a user's image, falling back to their initials on a tinted
	// disc when no avatar is set. One component so avatars look identical across
	// headers, leaderboards, profiles, and the admin console.
	let {
		src = '',
		name = '',
		size = 32
	}: { src?: string; name?: string; size?: number } = $props();

	const initials = $derived(
		(name || '?')
			.trim()
			.split(/\s+/)
			.slice(0, 2)
			.map((w) => w[0]?.toUpperCase() ?? '')
			.join('') || '?'
	);
</script>

{#if src}
	<img class="avatar" {src} alt={name} width={size} height={size} style="--sz: {size}px" referrerpolicy="no-referrer" />
{:else}
	<span
		class="avatar fallback"
		style="--sz: {size}px; font-size: {Math.round(size * 0.4)}px"
		aria-label={name}
	>
		{initials}
	</span>
{/if}

<style>
	.avatar {
		width: var(--sz);
		height: var(--sz);
		border-radius: 50%;
		flex-shrink: 0;
		object-fit: cover;
		background: var(--surface-2);
	}
	.fallback {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		color: var(--accent);
		border: 1px solid var(--border);
		font-weight: 600;
		line-height: 1;
		user-select: none;
	}
</style>
