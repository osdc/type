<script lang="ts">
	import { onMount } from 'svelte';
	import { initKeyboard, type KeyboardHandle } from './keyboard';
	import type { KeyThemeName } from './themes';

	let { height, theme = 'dolch', class: className = '' }: {
		height?: number;
		theme?: KeyThemeName;
		class?: string;
	} = $props();

	let container: HTMLDivElement;
	let handle: KeyboardHandle | null = null;
	let mounted = $state(false);

	onMount(() => {
		mounted = true;
		return () => {
			mounted = false;
			handle?.destroy();
			handle = null;
		};
	});

	$effect(() => {
		if (!mounted) return;
		const selectedTheme = theme;
		let cancelled = false;
		void (async () => {
			await document.fonts.load('80px legends');
			if (!cancelled) handle = initKeyboard(container, selectedTheme);
		})();
		return () => {
			cancelled = true;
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
	export function highlight(eventCode: string, durationMs = 150) {
		handle?.highlight(eventCode, durationMs);
	}
</script>

<div bind:this={container} class={className} style:height={height ? `${height}px` : undefined} style:width="100%"></div>
