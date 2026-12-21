<script lang="ts">
	import { onDestroy } from 'svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { api } from '$lib/api';
	import { RunClient, type RaceInfo, type RunResult } from '$lib/runclient';
	import type { EnrollmentView } from '$lib/types';
	import Modal from '$lib/components/Modal.svelte';
	import TypingStage from '$lib/components/TypingStage.svelte';
	import { SKIP_WORD_KEY } from '$lib/typing';

	let { data } = $props();

	const competition = $derived(data.competition);
	let enrollment = $state<EnrollmentView | undefined>();

	type Phase = 'idle' | 'connecting' | 'typing' | 'grading' | 'result';
	let phase = $state<Phase>('idle');
	let error = $state('');

	let prompt = $state('');
	let durationMs = $state(0);
	let result = $state<RunResult | null>(null);

	let client: RunClient | null = null;
	let gradingTimer: ReturnType<typeof setTimeout> | null = null;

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

	const creditsLeft = $derived(enrollment?.creditsLeft ?? 0);
	const canPlay = $derived(
		competition.status === 'open' && creditsLeft > 0 && (phase === 'idle' || phase === 'result')
	);

	$effect(() => {
		enrollment = data.enrollment;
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
		durationMs = 0;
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
				onResult: (r: RunResult) => {
					clearGradingTimer();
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
		client?.close();
		client = null;
	}

	function recordKey(key: string) {
		if (key === SKIP_WORD_KEY) client?.recordSkipWord();
		else client?.recordKey(key);
	}

	function submitRun() {
		if (phase !== 'typing' || !client) return;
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

	onDestroy(() => {
		clearGradingTimer();
		cleanupClient();
	});
</script>

<svelte:window onbeforeunload={phase === 'typing' || phase === 'grading' ? (e) => e.preventDefault() : undefined} />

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
		<TypingStage {prompt} {durationMs} grading={phase === 'grading'} onkey={recordKey} ondone={submitRun} />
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
