<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		open = $bindable(false),
		title = '',
		onclose,
		children,
		footer
	}: {
		open?: boolean;
		title?: string;
		onclose?: () => void;
		children?: Snippet;
		footer?: Snippet;
	} = $props();

	let dialogEl = $state<HTMLDivElement | null>(null);

	function close() {
		open = false;
		onclose?.();
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			e.preventDefault();
			close();
		}
	}

	// Move focus into the dialog when it opens.
	$effect(() => {
		if (open && dialogEl) dialogEl.focus();
	});
</script>

{#if open}
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div class="backdrop" onclick={close}>
		<div
			class="dialog card"
			role="dialog"
			aria-modal="true"
			aria-label={title}
			tabindex="-1"
			bind:this={dialogEl}
			onkeydown={onKeydown}
			onclick={(e) => e.stopPropagation()}
		>
			{#if title}<h2 class="dialog-title">{title}</h2>{/if}
			<div class="dialog-body">
				{@render children?.()}
			</div>
			{#if footer}
				<div class="dialog-footer">
					{@render footer()}
				</div>
			{/if}
		</div>
	</div>
{/if}

<style>
	.backdrop {
		position: fixed;
		inset: 0;
		background: rgba(0, 0, 0, 0.6);
		display: flex;
		align-items: center;
		justify-content: center;
		padding: 1rem;
		z-index: 50;
	}
	.dialog {
		width: 100%;
		max-width: 440px;
		outline: none;
		box-shadow: 0 12px 40px rgba(0, 0, 0, 0.4);
	}
	.dialog-title {
		margin: 0 0 0.75rem;
		font-size: 1.2rem;
	}
	.dialog-body {
		color: var(--text);
	}
	.dialog-footer {
		display: flex;
		justify-content: flex-end;
		gap: 0.75rem;
		margin-top: 1.25rem;
	}
</style>
