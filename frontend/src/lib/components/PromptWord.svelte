<script lang="ts">
	let {
		start,
		chars,
		localVisible,
		isCurrentWord,
		statuses
	}: {
		start: number;
		chars: string[];
		localVisible: number;
		isCurrentWord: boolean;
		statuses: string;
	} = $props();

	const wordState = $derived(
		localVisible <= 0 && !isCurrentWord
			? 'pending'
			: localVisible >= chars.length && !isCurrentWord
				? 'done'
				: 'active'
	);
</script>

<span class="word" data-word-state={wordState}
	>{#each chars as ch, j (start + j)}<span
			data-char-index={start + j}
			class={j < localVisible ? (statuses[j] === 'o' ? 'ok' : 'bad') : isCurrentWord && j === localVisible ? 'cur' : ''}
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
