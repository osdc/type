<script lang="ts">
	import { onDestroy } from 'svelte';
	import { api } from '$lib/api';
	import { RunClient, type RaceInfo, type RunResult } from '$lib/runclient';
	import type { EnrollmentView } from '$lib/types';

	let { data } = $props();

	const competition = $derived(data.competition);
	let enrollment = $state<EnrollmentView | undefined>();

	type Phase = 'idle' | 'connecting' | 'typing' | 'grading' | 'result';
	let phase = $state<Phase>('idle');
	let error = $state('');

	let prompt = $state('');
	let typed = $state<string[]>([]);
	let result = $state<RunResult | null>(null);
	let durationMs = $state(0);
	let timeLeft = $state(0);
	let promptEl = $state<HTMLDivElement | null>(null);

	let client: RunClient | null = null;
	let gradingTimer: ReturnType<typeof setTimeout> | null = null;
	let raceTimer: ReturnType<typeof setTimeout> | null = null;
	let tickTimer: ReturnType<typeof setInterval> | null = null;

	function clearGradingTimer() {
		if (gradingTimer) {
			clearTimeout(gradingTimer);
			gradingTimer = null;
		}
	}

	function clearRaceTimers() {
		if (raceTimer) clearTimeout(raceTimer);
		if (tickTimer) clearInterval(tickTimer);
		raceTimer = null;
		tickTimer = null;
	}

	const creditsLeft = $derived(enrollment?.creditsLeft ?? 0);
	const canPlay = $derived(
		competition.status === 'open' && creditsLeft > 0 && (phase === 'idle' || phase === 'result')
	);
	const promptChars = $derived([...prompt]);
	const isTimeMode = $derived(durationMs > 0);

	$effect(() => {
		enrollment = data.enrollment;
	});

	// Keep the active character in view for long (time-mode) prompts.
	$effect(() => {
		void typed.length;
		promptEl?.querySelector('.cur')?.scrollIntoView({ block: 'nearest' });
	});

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
		durationMs = 0;
		timeLeft = 0;
		phase = 'connecting';
		try {
			client = new RunClient({
				onRace: (race: RaceInfo) => {
					prompt = race.prompt;
					durationMs = race.durationMs ?? 0;
					phase = 'typing';
				},
				onStart: () => {
					if (durationMs > 0) startRaceTimer(durationMs);
				},
				onResult: (r: RunResult) => {
					clearGradingTimer();
					clearRaceTimers();
					result = r;
					phase = 'result';
					if (enrollment) enrollment = { ...enrollment, creditsLeft: r.creditsLeft };
					cleanupClient();
				},
				onError: (code) => {
					clearGradingTimer();
					error = code;
					phase = 'idle';
					cleanupClient();
				},
				onClose: () => {
					// If the socket drops while we're still waiting on a grade, don't hang
					// at "Grading…" forever — surface it so the player can retry.
					if (phase === 'grading' || phase === 'typing') {
						clearGradingTimer();
						error = 'Connection lost before grading finished. Please try again.';
						phase = 'idle';
					}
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
		clearRaceTimers();
		client?.close();
		client = null;
	}

	// startRaceTimer drives the time-mode countdown and auto-submits at expiry.
	function startRaceTimer(ms: number) {
		clearRaceTimers();
		const deadline = Date.now() + ms;
		timeLeft = Math.ceil(ms / 1000);
		tickTimer = setInterval(() => {
			timeLeft = Math.max(0, Math.ceil((deadline - Date.now()) / 1000));
		}, 200);
		raceTimer = setTimeout(() => submitRun(), ms);
	}

	// submitRun flushes keys, signals done, and arms the grading watchdog.
	function submitRun() {
		if (phase !== 'typing' || !client) return;
		clearRaceTimers();
		phase = 'grading';
		client.done();
		// Watchdog: a healthy grade returns within a second or two. If nothing
		// comes back, fail loudly instead of spinning forever.
		clearGradingTimer();
		gradingTimer = setTimeout(() => {
			if (phase === 'grading') {
				error = 'Grading timed out. Please try again.';
				phase = 'idle';
				cleanupClient();
			}
		}, 15000);
	}

	function onKeydown(e: KeyboardEvent) {
		if (phase !== 'typing' || !client) return;
		// Synthetic events dispatched by in-page JS report isTrusted=false. Cheap
		// barrier against the laziest scripting; the backend is the real defense.
		if (!e.isTrusted) return;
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
			// Fixed-words mode ends when the prompt is fully typed. Time mode ends on
			// the clock (see startRaceTimer), so don't finish early there.
			if (!isTimeMode && typed.length >= promptChars.length) {
				submitRun();
			}
		}
	}

	function charClass(i: number): string {
		if (i >= typed.length) return i === typed.length ? 'cur' : '';
		return typed[i] === promptChars[i] ? 'ok' : 'bad';
	}

	onDestroy(() => {
		clearGradingTimer();
		cleanupClient();
	});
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
		{#if isTimeMode}
			<div class="timer" class:low={timeLeft <= 5}>{timeLeft}s</div>
		{/if}
		<div class="prompt" class:grading={phase === 'grading'} class:scroll={isTimeMode} bind:this={promptEl}>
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
	.prompt.scroll {
		max-height: 9.6rem;
		overflow-y: hidden;
	}
	.prompt.grading {
		opacity: 0.6;
	}
	.timer {
		font-size: 2.2rem;
		font-weight: 700;
		color: var(--accent);
		margin: 1rem 0 0.25rem;
		font-variant-numeric: tabular-nums;
	}
	.timer.low {
		color: var(--error);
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
