<script lang="ts">
	import { onMount } from 'svelte';
	import { initKeyboard, type KeyboardHandle } from './keyboard';

	let { height = 280, class: className = '' }: {
		height?: number;
		class?: string;
	} = $props();

	let container: HTMLDivElement;
	let handle: KeyboardHandle | null = null;

	onMount(() => {
		try {
			handle = initKeyboard(container, height);
		} catch (e) {
			console.error('keyboard init failed', e);
		}
		return () => {
			handle?.destroy();
			handle = null;
		};
	});

	export function press(code: string) {
		handle?.press(code);
	}
	export function release(code: string) {
		handle?.release(code);
	}
</script>

<div bind:this={container} class={className} style="height:{height}px;width:100%;max-width:800px;margin:0 auto;"></div>
