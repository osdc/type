<script lang="ts">
	// A keyboard-accessible custom dropdown replacing the native <select>, styled to
	// match the theme. Value is bindable.
	type Option = { value: string; label: string };

	let {
		value = $bindable(''),
		options,
		placeholder = 'Select…',
		id,
		onchange
	}: {
		value?: string;
		options: Option[];
		placeholder?: string;
		id?: string;
		onchange?: (value: string) => void;
	} = $props();

	let open = $state(false);
	let rootEl = $state<HTMLDivElement | null>(null);
	let activeIndex = $state(-1);

	const selected = $derived(options.find((o) => o.value === value));

	function toggle() {
		open = !open;
		if (open) activeIndex = Math.max(0, options.findIndex((o) => o.value === value));
	}

	function choose(opt: Option) {
		const changed = opt.value !== value;
		value = opt.value;
		open = false;
		if (changed) onchange?.(value);
	}

	function onKeydown(e: KeyboardEvent) {
		if (!open) {
			if (e.key === 'Enter' || e.key === ' ' || e.key === 'ArrowDown') {
				e.preventDefault();
				toggle();
			}
			return;
		}
		if (e.key === 'Escape') {
			e.preventDefault();
			open = false;
		} else if (e.key === 'ArrowDown') {
			e.preventDefault();
			activeIndex = Math.min(options.length - 1, activeIndex + 1);
		} else if (e.key === 'ArrowUp') {
			e.preventDefault();
			activeIndex = Math.max(0, activeIndex - 1);
		} else if (e.key === 'Enter') {
			e.preventDefault();
			if (options[activeIndex]) choose(options[activeIndex]);
		}
	}

	function onWindowClick(e: MouseEvent) {
		if (rootEl && !rootEl.contains(e.target as Node)) open = false;
	}
</script>

<svelte:window onclick={onWindowClick} />

<div class="select" bind:this={rootEl}>
	<button
		type="button"
		{id}
		class="trigger"
		aria-haspopup="listbox"
		aria-expanded={open}
		onclick={toggle}
		onkeydown={onKeydown}
	>
		<span class:placeholder={!selected}>{selected?.label ?? placeholder}</span>
		<span class="chev" class:up={open}>▾</span>
	</button>
	{#if open}
		<ul class="menu card" role="listbox">
			{#each options as opt, i (opt.value)}
				<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
				<li
					role="option"
					aria-selected={opt.value === value}
					class:active={i === activeIndex}
					class:current={opt.value === value}
					onmouseenter={() => (activeIndex = i)}
					onclick={() => choose(opt)}
				>
					{opt.label}
				</li>
			{/each}
		</ul>
	{/if}
</div>

<style>
	.select {
		position: relative;
		width: 100%;
	}
	.trigger {
		width: 100%;
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.5rem;
		background: var(--surface);
		text-align: left;
	}
	.trigger .placeholder {
		color: var(--muted);
	}
	.chev {
		color: var(--muted);
		transition: transform 0.12s ease;
	}
	.chev.up {
		transform: rotate(180deg);
	}
	.menu {
		position: absolute;
		top: calc(100% + 4px);
		left: 0;
		right: 0;
		margin: 0;
		padding: 0.25rem;
		list-style: none;
		max-height: 240px;
		overflow-y: auto;
		z-index: 30;
	}
	.menu li {
		padding: 0.4rem 0.6rem;
		border-radius: calc(var(--radius) - 4px);
		cursor: pointer;
	}
	.menu li.active {
		background: var(--surface-2);
	}
	.menu li.current {
		color: var(--accent);
	}
</style>
