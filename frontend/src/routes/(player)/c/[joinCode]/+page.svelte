<script lang="ts">
	import { onDestroy } from 'svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { api } from '$lib/api';
	import { RunClient, type RaceInfo, type RunResult } from '$lib/runclient';
	import type { EnrollmentView } from '$lib/types';
	import Modal from '$lib/components/Modal.svelte';
	import { KeySimKeyboard } from '$lib/keysim';
	import { applyTypingKey, isWordSkip, SKIP_WORD_KEY } from '$lib/typing';

	let { data } = $props();

	const competition = $derived(data.competition);
	let enrollment = $state<EnrollmentView | undefined>();

	type Phase = 'idle' | 'connecting' | 'typing' | 'grading' | 'result';
	let phase = $state<Phase>('idle');
	let error = $state('');

	let prompt = $state('');
	let typed = $state<string[]>([]);
	let skipped = $state<Set<number>>(new Set());
	let visibleLength = $state(0);
	let skipAnimating = false;
	let skipFrame = 0;
	let result = $state<RunResult | null>(null);
	let durationMs = $state(0);
	let timeLeft = $state(0);
	let promptEl = $state<HTMLDivElement | null>(null);
	let cursorX = $state(0);
	let cursorY = $state(0);
	let cursorHeight = $state(0);
	let cursorFrame = 0;

	let client: RunClient | null = null;
	let gradingTimer: ReturnType<typeof setTimeout> | null = null;
	let raceTimer: ReturnType<typeof setTimeout> | null = null;
	let tickTimer: ReturnType<typeof setInterval> | null = null;
	let keyboard = $state<typeof KeySimKeyboard.prototype | null>(null);

	let confirmQuit = $state(false);
	let pendingUrl = $state<string | null>(null);
	let isLeaving = false;

	beforeNavigate((nav) => {
		if (isLeaving) return;
		if (phase !== 'typing' && phase !== 'grading') return;
		nav.cancel();
		pendingUrl = nav.to?.url.href ?? null;
		confirmQuit = true;
	});

	function doQuit() {
		confirmQuit = false;
		isLeaving = true;
		if (client && (phase === 'typing' || phase === 'grading')) client.abandon();
		cleanupClient();
		phase = 'idle';
		if (pendingUrl) {
			const url = pendingUrl;
			pendingUrl = null;
			goto(url);
		}
	}

	function cancelQuit() {
		confirmQuit = false;
		pendingUrl = null;
	}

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

	$effect(() => {
		void visibleLength;
		void promptChars.length;
		promptEl?.querySelector('.cur')?.scrollIntoView({ block: 'nearest' });
		if (cursorFrame) cancelAnimationFrame(cursorFrame);
		cursorFrame = requestAnimationFrame(syncCursor);
	});

	function syncCursor() {
		if (!promptEl) return;
		const root = promptEl.getBoundingClientRect();
		const active = promptEl.querySelector<HTMLElement>(`[data-char-index="${visibleLength}"]`);
		const previous = promptEl.querySelector<HTMLElement>(`[data-char-index="${visibleLength - 1}"]`);
		const box = active?.getBoundingClientRect() ?? previous?.getBoundingClientRect();
		if (!box) return;
		cursorX = (active ? box.left : box.right) - root.left;
		cursorY = box.top - root.top;
		cursorHeight = box.height;
	}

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
		skipped = new Set();
		visibleLength = 0;
		clearSkipAnimation();
		durationMs = 0;
		timeLeft = 0;
		phase = 'connecting';
		confirmQuit = false;
		pendingUrl = null;
		isLeaving = false;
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
		clearSkipAnimation();
		clearRaceTimers();
		client?.close();
		client = null;
	}

	function startRaceTimer(ms: number) {
		clearRaceTimers();
		const deadline = Date.now() + ms;
		timeLeft = Math.ceil(ms / 1000);
		tickTimer = setInterval(() => {
			timeLeft = Math.max(0, Math.ceil((deadline - Date.now()) / 1000));
		}, 200);
		raceTimer = setTimeout(() => submitRun(), ms);
	}

	function submitRun() {
		if (phase !== 'typing' || !client) return;
		clearSkipAnimation();
		clearRaceTimers();
		phase = 'grading';
		client.done();
		clearGradingTimer();
		gradingTimer = setTimeout(() => {
			if (phase === 'grading') {
				error = 'Grading timed out. Please try again.';
				phase = 'idle';
				cleanupClient();
			}
		}, 15000);
	}

	function clearSkipAnimation() {
		if (skipFrame) cancelAnimationFrame(skipFrame);
		skipFrame = 0;
		skipAnimating = false;
	}

	function animateSkip(from: number, to: number) {
		clearSkipAnimation();
		skipAnimating = true;
		visibleLength = from;
		let previous = 0;
		let carry = 0;
		const frame = (now: number) => {
			if (!previous) previous = now;
			carry += (now - previous) / (1000 / 60);
			previous = now;
			const advance = Math.floor(carry);
			if (advance > 0) {
				visibleLength = Math.min(to, visibleLength + advance);
				carry -= advance;
			}
			if (visibleLength < to) {
				skipFrame = requestAnimationFrame(frame);
				return;
			}
			skipFrame = 0;
			skipAnimating = false;
			if (!isTimeMode && typed.length >= promptChars.length) submitRun();
		};
		skipFrame = requestAnimationFrame(frame);
	}

	function applyKey(key: string) {
		const before = typed.length;
		const next = applyTypingKey(promptChars, { typed, skipped }, key);
		typed = next.typed;
		skipped = next.skipped;
		if (key === SKIP_WORD_KEY) {
			animateSkip(before, typed.length);
			return;
		}
		visibleLength = typed.length;
		if (!isTimeMode && typed.length >= promptChars.length) submitRun();
	}

	function onKeydown(e: KeyboardEvent) {
		if (phase !== 'typing' || !client) return;
		if (!e.isTrusted) return;
		if (e.metaKey || e.ctrlKey || e.altKey) return;

		if (skipAnimating) return;
		keyboard?.highlight(e.code);

		if (e.key === 'Backspace') {
			e.preventDefault();
			if (typed.length > 0) {
				applyKey('\b');
				client.recordKey('\b');
			}
			return;
		}

		if (e.key === ' ') {
			e.preventDefault();
			if (isWordSkip(promptChars, typed.length, e.key)) {
				applyKey(SKIP_WORD_KEY);
				client.recordSkipWord();
				return;
			}
		}

		if (e.key.length === 1) {
			e.preventDefault();
			applyKey(e.key);
			client.recordKey(e.key);
		}
	}

	function charClass(i: number): string {
		if (i >= visibleLength) return i === visibleLength ? 'cur' : '';
		if (skipped.has(i)) return 'bad';
		return typed[i] === promptChars[i] ? 'ok' : 'bad';
	}

	onDestroy(() => {
		if (cursorFrame) cancelAnimationFrame(cursorFrame);
		clearGradingTimer();
		cleanupClient();
	});
</script>

<svelte:window onkeydown={onKeydown} onbeforeunload={phase === 'typing' || phase === 'grading' ? (e) => e.preventDefault() : undefined} />

<Modal bind:open={confirmQuit} title="Quit?">
	<p>Leaving will forfeit this run.</p>
	<p class="muted">Credits left: <strong>{creditsLeft}</strong></p>
	{#snippet footer()}
		<button onclick={cancelQuit}>Keep typing</button>
		<button class="primary" onclick={doQuit}>Quit</button>
	{/snippet}
</Modal>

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
			{#each promptChars as ch, i (i)}<span data-char-index={i} class={charClass(i)}>{ch}</span>{/each}
			<i class="typing-caret" style="transform:translate3d({cursorX}px,{cursorY}px,0);height:{cursorHeight}px"></i>
		</div>
		<KeySimKeyboard bind:this={keyboard} height={280} />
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
			<a class="analysis-link" href="/c/{data.code}/attempts/{result.raceId}">Analyze run →</a>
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
	.head {
		display: flex;
		gap: 1rem;
		align-items: center;
		margin-bottom: 0.5rem;
	}
	.prompt {
		position: relative;
		font-size: 1.2rem;
		line-height: 2rem;
		letter-spacing: 0.5px;
		color: var(--muted);
		margin: 0.75rem 0 0.25rem;
		user-select: none;
	}
	.prompt.scroll {
		max-height: 6rem;
		overflow-y: hidden;
	}
	.prompt.grading {
		opacity: 0.6;
	}
	.timer {
		font-size: 1.8rem;
		font-weight: 700;
		color: var(--accent);
		margin: 0.5rem 0 0;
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
	.typing-caret {
		position: absolute;
		left: 0;
		top: 0;
		width: 2px;
		background: var(--accent);
		pointer-events: none;
		transition: transform 72ms linear, height 72ms linear;
		will-change: transform, height;
		animation: blink 1s step-end infinite;
	}
	@keyframes blink {
		0%, 50% { opacity: 1; }
		51%, 100% { opacity: 0; }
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
	.analysis-link {
		display: inline-block;
		margin-top: 0.25rem;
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
