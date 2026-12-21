<script lang="ts">
	import { onDestroy } from 'svelte';
	import { api } from '$lib/api';
	import { RunClient, SKIP_WORD_KEY } from '$lib/runclient';
	import TypingStage, { type TypingOutcome } from '$lib/components/TypingStage.svelte';

	let { data } = $props();

	type Mode = 'words' | 'time';
	type Result = {
		wpm: number;
		acc: number;
		correct: number;
		incorrect: number;
		seconds: number;
		verdict?: string;
		shareId?: string;
	};
	const presets: Record<Mode, number[]> = { words: [10, 25, 50, 100], time: [15, 30, 60, 120] };

	let mode = $state<Mode>('words');
	let value = $state(25);
	let prompt = $state('');
	let durationMs = $state(0);
	let run = $state(0);
	let error = $state('');
	let saving = $state(false);
	let copied = $state(false);
	let result = $state<Result | null>(null);
	let latest = 0;
	let client: RunClient | null = null;

	function dropClient() {
		client?.abandon();
		client?.close();
		client = null;
	}

	function show(id: number, text: string, ms: number) {
		if (id !== latest) return;
		prompt = text;
		durationMs = ms;
		run++;
	}

	async function guestPrompt(id: number) {
		const res = await api.get<{ prompt: string; durationMs: number }>(
			`/api/practice?type=${mode}&value=${value}`
		);
		show(id, res.prompt, res.durationMs);
	}

	async function serverPrompt(id: number) {
		const c = new RunClient({
			onRace: (r) => show(id, r.prompt, r.durationMs ?? 0),
			onResult: (r) => {
				if (c !== client || !result) return;
				saving = false;
				result = {
					...result,
					wpm: Math.round(r.wpm),
					acc: r.acc,
					verdict: r.verdict,
					shareId: r.verdict === 'accepted' ? r.raceId : undefined
				};
				client = null;
				c.close();
			},
			onError: () => lost(c),
			onClose: () => lost(c)
		});
		client = c;
		try {
			await c.connect();
		} catch (e) {
			client = null;
			throw e;
		}
		if (id === latest) c.practice(mode, value);
	}

	function lost(c: RunClient) {
		if (c !== client) return;
		client = null;
		if (saving) {
			saving = false;
			error = 'Could not save this run.';
		}
	}

	async function load() {
		(document.activeElement as HTMLElement | null)?.blur();
		const id = ++latest;
		dropClient();
		error = '';
		result = null;
		saving = false;
		copied = false;
		try {
			if (data.player) await serverPrompt(id).catch(() => guestPrompt(id));
			else await guestPrompt(id);
		} catch {
			if (id === latest) error = 'Could not load a prompt. Try again.';
		}
	}

	function pick(m: Mode, v: number) {
		mode = m;
		value = v;
		load();
	}

	function recordKey(key: string) {
		if (key === SKIP_WORD_KEY) client?.recordSkipWord();
		else client?.recordKey(key);
	}

	function done({ typed, skipped, elapsedMs }: TypingOutcome) {
		const chars = [...prompt];
		const correct = typed.filter((c, i) => !skipped.has(i) && c === chars[i]).length;
		const minutes = elapsedMs / 60000;
		result = {
			wpm: minutes > 0 ? Math.round(correct / 5 / minutes) : 0,
			acc: typed.length ? correct / typed.length : 0,
			correct,
			incorrect: typed.length - correct,
			seconds: Math.round(elapsedMs / 100) / 10
		};
		if (client) {
			saving = true;
			client.done();
		}
	}

	async function share() {
		if (!result?.shareId) return;
		await navigator.clipboard.writeText(`${location.origin}/r/${result.shareId}`);
		copied = true;
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.key !== 'Tab' || document.activeElement !== document.body) return;
		e.preventDefault();
		load();
	}

	onDestroy(dropClient);
	load();
</script>

<svelte:window onkeydown={onKeydown} />

<div class="head wide focus-hide">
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
		<div class="actions">
			<button class="primary" onclick={load}>Next test</button>
			{#if result.shareId}
				<button onclick={share}>{copied ? 'Link copied' : 'Copy share link'}</button>
				<a href="/r/{result.shareId}">View result →</a>
			{/if}
			<span class="muted hint">or press Tab</span>
		</div>
		{#if saving}
			<p class="muted">Saving to your profile…</p>
		{:else if result.verdict && result.verdict !== 'accepted'}
			<p class="muted">Not saved to your profile: this run was {result.verdict}.</p>
		{:else if result.shareId}
			<p class="muted">Saved to <a href="/u/{data.player?.username}">your profile</a>.</p>
		{:else if !data.player}
			<p class="muted">
				<a href="/auth/github/login">Sign in with GitHub</a> to save results, share them and join
				competitions.
			</p>
		{/if}
	</div>
{:else if prompt}
	{#key run}
		<TypingStage {prompt} {durationMs} onkey={recordKey} ondone={done} />
	{/key}
	<p class="muted hint focus-hide">Start typing to begin · Tab for a new test</p>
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
		color: var(--on-accent);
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
	.actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem;
	}
	.hint {
		font-size: 0.85rem;
		margin-left: 0.5rem;
	}
	.err {
		color: var(--error);
	}
</style>
