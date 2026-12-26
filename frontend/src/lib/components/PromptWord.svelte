<script lang="ts">
	let { start, chars, statuses }: { start: number; chars: string[]; statuses: string } = $props();
</script>

<span class="word"
	>{#each chars as ch, j (start + j)}<span
			data-char-index={start + j}
			class={statuses[j] === 'o' ? 'ok' : statuses[j] === 'x' ? 'bad' : ''}
			>{ch}</span
		>{/each}</span
>

<style>
	.word {
		display: inline-block;
		white-space: pre;
	}
	.ok {
		color: var(--text);
	}
	.bad {
		color: var(--error);
		text-decoration: underline;
	}
</style>
