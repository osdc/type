<script lang="ts">
	import { api } from '$lib/api';
	import TypingStage, { type TypingOutcome } from '$lib/components/TypingStage.svelte';

	let { data } = $props();

	type Mode = 'words' | 'time';
	const presets: Record<Mode, number[]> = { words: [10, 25, 50, 100], time: [15, 30, 60, 120] };

	let mode = $state<Mode>('words');
	let value = $state(25);
	let prompt = $state('');
	let durationMs = $state(0);
	let run = $state(0);
	let error = $state('');
	let latest = 0;
	let result = $state<{ wpm: number; acc: number; correct: number; incorrect: number; seconds: number } | null>(null);

	async function load() {
		(document.activeElement as HTMLElement | null)?.blur();
		const id = ++latest;
		error = '';
		result = null;
		try {
			const res = await api.get<{ prompt: string; durationMs: number }>(
				`/api/practice?type=${mode}&value=${value}`
			);
			if (id !== latest) return;
			prompt = res.prompt;
			durationMs = res.durationMs;
			run++;
		} catch {
			if (id === latest) error = 'Could not load a prompt. Try again.';
		}
	}

	function pick(m: Mode, v: number) {
		mode = m;
		value = v;
		load();
	}

	function done({ typed, skipped, elapsedMs }: TypingOutcome) {
		const chars = [...prompt];
		const correct = typed.filter((c, i) => !skipped.has(i) && c === chars[i]).length;
		const incorrect = typed.length - correct;
		const minutes = elapsedMs / 60000;
		result = {
			wpm: minutes > 0 ? Math.round(correct / 5 / minutes) : 0,
			acc: typed.length ? correct / typed.length : 0,
			correct,
			incorrect,
			seconds: Math.round(elapsedMs / 100) / 10
		};
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.key !== 'Tab' || document.activeElement !== document.body) return;
		e.preventDefault();
		load();
	}

	load();
</script>

<svelte:window onkeydown={onKeydown} />

<div class="head">
	<h1>Practice</h1>
	<div class="modes" role="group" aria-label="Test length">
		{#each Object.entries(presets) as [m, values] (m)}
			<span class="muted">{m}</span>
			{#each values as v (v)}
				<button class:active={mode === m && value === v} onclick={() => pick(m as Mode, v)}>{v}</button>
			{/each}
		{/each}
	</div>
</div>

{#if error}<p class="err">{error}</p>{/if}

{#if result}
	<div class="card result">
		<div class="metrics">
			<div><span class="big">{result.wpm}</span><span class="lbl">wpm</span></div>
			<div><span class="big">{Math.round(result.acc * 100)}%</span><span class="lbl">accuracy</span></div>
			<div><span class="big">{result.correct}/{result.incorrect}</span><span class="lbl">correct / wrong chars</span></div>
			<div><span class="big">{result.seconds}s</span><span class="lbl">time</span></div>
		</div>
		<button class="primary" onclick={load}>Next test</button>
		<span class="muted hint">or press Tab</span>
		{#if !data.player}
			<p class="muted">
				Want to compete? <a href="/auth/github/login">Sign in with GitHub</a> to join a competition.
			</p>
		{/if}
	</div>
{:else if prompt}
	{#key run}
		<TypingStage {prompt} {durationMs} ondone={done} />
	{/key}
	<p class="muted hint">Start typing to begin · Tab for a new test</p>
{/if}

<style>
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
	}
	.head h1 {
		margin: 0;
	}
	.modes {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.35rem;
	}
	.modes span:not(:first-child) {
		margin-left: 0.75rem;
	}
	.modes button {
		padding: 0.3rem 0.6rem;
	}
	.modes button.active {
		color: var(--bg);
		background: var(--accent);
		border-color: var(--accent);
	}
	.metrics {
		display: flex;
		flex-wrap: wrap;
		gap: 2.5rem;
		margin-bottom: 1rem;
	}
	.big {
		display: block;
		font-size: 2.4rem;
		color: var(--accent);
		font-variant-numeric: tabular-nums;
	}
	.lbl {
		color: var(--muted);
		font-size: 0.85rem;
	}
	.result {
		margin-top: 1rem;
	}
	.hint {
		font-size: 0.85rem;
		margin-left: 0.5rem;
	}
	.err {
		color: var(--error);
	}
</style>
