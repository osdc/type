<script lang="ts">
	import { onDestroy } from 'svelte';
	import { api } from '$lib/api';
	import { RunClient, type RaceInfo, type RunResult } from '$lib/runclient';
	import type { EnrollmentView } from '$lib/types';

	let { data } = $props();

	let competition = $state(data.competition);
	let enrollment = $state<EnrollmentView | undefined>(data.enrollment);

	type Phase = 'idle' | 'connecting' | 'typing' | 'grading' | 'result';
	let phase = $state<Phase>('idle');
	let error = $state('');

	let prompt = $state('');
	let typed = $state<string[]>([]);
	let result = $state<RunResult | null>(null);

	let client: RunClient | null = null;

	const creditsLeft = $derived(enrollment?.creditsLeft ?? 0);
	const canPlay = $derived(
		competition.status === 'open' && creditsLeft > 0 && (phase === 'idle' || phase === 'result')
	);
	const promptChars = $derived([...prompt]);

	async function enroll() {
		error = '';
		try {
			const res = await api.post<{ enrollment: EnrollmentView }>(
				`/api/c/${data.code}/enroll`
			);
			enrollment = res.enrollment;
		} catch {
			error = 'Could not enroll.';
		}
	}

	async function play() {
		error = '';
		result = null;
		typed = [];
		phase = 'connecting';
		try {
			client = new RunClient({
				onRace: (race: RaceInfo) => {
					prompt = race.prompt;
					phase = 'typing';
				},
				onResult: (r: RunResult) => {
					result = r;
					phase = 'result';
					if (enrollment) enrollment = { ...enrollment, creditsLeft: r.creditsLeft };
					cleanupClient();
				},
				onError: (code) => {
					error = code;
					phase = 'idle';
					cleanupClient();
				}
			});
			await client.connect();
			client.join(competition.id, crypto.randomUUID());
		} catch {
			error = 'Connection failed.';
			phase = 'idle';
			cleanupClient();
		}
	}

	function cleanupClient() {
		client?.close();
		client = null;
	}

	function onKeydown(e: KeyboardEvent) {
		if (phase !== 'typing' || !client) return;
		if (e.metaKey || e.ctrlKey || e.altKey) return;

		if (e.key === 'Backspace') {
			e.preventDefault();
			if (typed.length > 0) {
				typed = typed.slice(0, -1);
				client.recordKey('\b');
			}
			return;
		}
		if (e.key.length === 1) {
			e.preventDefault();
			typed = [...typed, e.key];
			client.recordKey(e.key);
			if (typed.length >= promptChars.length) {
				phase = 'grading';
				client.done();
			}
		}
	}

	function charClass(i: number): string {
		if (i >= typed.length) return i === typed.length ? 'cur' : '';
		return typed[i] === promptChars[i] ? 'ok' : 'bad';
	}

	onDestroy(cleanupClient);
</script>

<svelte:window onkeydown={onKeydown} />

<a href="/" class="back">← Home</a>

<div class="head">
	<h1>{competition.name}</h1>
	<span class="status status-{competition.status}">{competition.status}</span>
</div>

{#if error}<p class="err">Error: {error}</p>{/if}

{#if !enrollment}
	<div class="card">
		<p>Join this competition to receive {competition.attempts} attempt(s).</p>
		<button class="primary" onclick={enroll}>Join competition</button>
	</div>
{:else}
	<p class="muted">
		Credits left: <strong>{creditsLeft}</strong> / {enrollment.creditsTotal} ·
		mode: {competition.mode} ·
		<a href="/c/{data.code}/leaderboard">Leaderboard →</a>
	</p>

	{#if competition.mode !== 'individual'}
		<div class="card">
			<p>This is a <strong>heat</strong> competition. Live racing UI is on the heat page.</p>
			<a class="btn primary" href="/c/{data.code}/heat">Go to heat lobby →</a>
		</div>
	{:else if phase === 'typing' || phase === 'grading'}
		<div class="prompt" class:grading={phase === 'grading'}>
			{#each promptChars as ch, i (i)}<span class={charClass(i)}>{ch}</span>{/each}
		</div>
		<p class="muted">{phase === 'grading' ? 'Grading…' : 'Type the text above. Just start typing.'}</p>
	{:else if phase === 'connecting'}
		<p class="muted">Connecting…</p>
	{:else if phase === 'result' && result}
		<div class="card result">
			<h2>Result</h2>
			<div class="metrics">
				<div><span class="big">{result.wpm}</span><span class="lbl">wpm</span></div>
				<div><span class="big">{Math.round(result.acc * 100)}%</span><span class="lbl">accuracy</span></div>
				<div><span class="big">{result.score}</span><span class="lbl">score</span></div>
			</div>
			<p class="verdict verdict-{result.verdict}">
				{result.verdict}{#if result.reasons?.length} — {result.reasons.join(', ')}{/if}
			</p>
		</div>
	{/if}

	{#if canPlay}
		<button class="primary big-btn" onclick={play}>
			{phase === 'result' ? 'Play again' : 'Play'}
		</button>
	{:else if creditsLeft === 0 && phase !== 'typing'}
		<p class="muted">No credits left.</p>
	{:else if competition.status !== 'open'}
		<p class="muted">Competition is {competition.status}.</p>
	{/if}
{/if}

<style>
	.back {
		display: inline-block;
		margin-bottom: 1rem;
	}
	.head {
		display: flex;
		gap: 1rem;
		align-items: center;
		margin-bottom: 0.5rem;
	}
	.prompt {
		font-size: 1.5rem;
		line-height: 2.4rem;
		letter-spacing: 0.5px;
		color: var(--muted);
		margin: 1.5rem 0;
		user-select: none;
	}
	.prompt.grading {
		opacity: 0.6;
	}
	.prompt .ok {
		color: var(--correct);
	}
	.prompt .bad {
		color: var(--error);
		text-decoration: underline;
	}
	.prompt .cur {
		background: var(--accent);
		color: #111;
		border-radius: 2px;
	}
	.result .metrics {
		display: flex;
		gap: 2.5rem;
		margin: 1rem 0;
	}
	.result .big {
		font-size: 2.4rem;
		color: var(--accent);
		display: block;
	}
	.result .lbl {
		color: var(--muted);
		font-size: 0.85rem;
	}
	.verdict {
		text-transform: capitalize;
	}
	.verdict-accepted {
		color: var(--correct);
	}
	.verdict-flagged {
		color: var(--accent);
	}
	.verdict-rejected,
	.verdict-error {
		color: var(--error);
	}
	.big-btn {
		font-size: 1.1rem;
		padding: 0.7rem 1.5rem;
	}
	.status-open {
		color: var(--correct);
	}
	.err {
		color: var(--error);
	}
</style>
