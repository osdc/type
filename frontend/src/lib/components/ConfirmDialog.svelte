<script lang="ts">
	import Modal from './Modal.svelte';

	let {
		open = $bindable(false),
		title = 'Are you sure?',
		message = '',
		confirmLabel = 'Confirm',
		cancelLabel = 'Cancel',
		danger = false,
		busy = false,
		onconfirm,
		oncancel
	}: {
		open?: boolean;
		title?: string;
		message?: string;
		confirmLabel?: string;
		cancelLabel?: string;
		danger?: boolean;
		busy?: boolean;
		onconfirm?: () => void;
		oncancel?: () => void;
	} = $props();

	function cancel() {
		open = false;
		oncancel?.();
	}
</script>

<Modal bind:open {title} onclose={cancel}>
	<p class="msg">{message}</p>
	{#snippet footer()}
		<button type="button" disabled={busy} onclick={cancel}>{cancelLabel}</button>
		<button
			type="button"
			class="primary"
			class:danger
			disabled={busy}
			onclick={() => onconfirm?.()}
		>
			{busy ? 'Working…' : confirmLabel}
		</button>
	{/snippet}
</Modal>

<style>
	.msg {
		margin: 0;
		color: var(--muted);
		line-height: 1.5;
	}
	button.danger {
		background: var(--error);
		border-color: var(--error);
		color: var(--on-accent);
	}
</style>
