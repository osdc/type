<script lang="ts">
	import { onDestroy } from 'svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { api } from '$lib/api';
	import {
		RunClient,
		type RaceInfo,
		type RunResult,
		type LobbyInfo,
		type BoardEntry
	} from '$lib/runclient';
	import type { EnrollmentView } from '$lib/types';
	import Modal from '$lib/components/Modal.svelte';
	import TypingStage from '$lib/components/TypingStage.svelte';
	import { SKIP_WORD_KEY } from '$lib/typing';

	let { data } = $props();

	const competition = $derived(data.competition);
	let enrollment = $state<EnrollmentView | undefined>();

	type Phase = 'idle' | 'lobby' | 'countdown' | 'racing' | 'grading' | 'result';
	let phase = $state<Phase>('idle');
	let error = $state('');

	let lobby = $state<LobbyInfo | null>(null);
	let countdownLeft = $state(0);
	let prompt = $state('');
	let board = $state<BoardEntry[]>([]);
	let result = $state<RunResult | null>(null);
	let durationMs = $state(0);

	let client: RunClient | null = null;
	let countdownTimer: ReturnType<typeof setInterval> | null = null;
	let gradingTimer: ReturnType<typeof setTimeout> | null = null;

	let confirmQuit = $state(false);
	let pendingUrl = $state<string | null>(null);
	let isLeaving = false;

	beforeNavigate((nav) => {
		if (isLeaving) return;
		if (phase !== 'racing' && phase !== 'grading') return;
		nav.cancel();
		pendingUrl = nav.to?.url.href ?? null;
		confirmQuit = true;
	});

	function doQuit() {
		confirmQuit = false;
		isLeaving = true;
		if (client && (phase === 'racing' || phase === 'grading')) client.abandon();
		cleanup();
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

	$effect(() => {
		enrollment = data.enrollment;
	});

	const canRace = $derived(
		competition.status === 'open' && creditsLeft > 0 && (phase === 'idle' || phase === 'result')
	);

	async function enroll() {
		try {
			const res = await api.post<{ enrollment: EnrollmentView }>(`/api/c/${data.code}/enroll`);
			enrollment = res.enrollment;
		} catch {
			error = 'Could not enroll.';
		}
	}

	async function race() {
		error = '';
		result = null;
		board = [];
		durationMs = 0;
		phase = 'lobby';
		confirmQuit = false;
		pendingUrl = null;
		isLeaving = false;
		try {
			client = new RunClient({
				onLobby: (l: LobbyInfo) => {
					lobby = l;
					if (phase !== 'countdown' && phase !== 'racing') phase = 'lobby';
				},
				onRace: (r: RaceInfo) => {
					prompt = r.prompt;
					durationMs = r.durationMs ?? 0;
					phase = 'countdown';
					startCountdown(r.startsAt);
				},
				onStart: () => {
					stopCountdown();
					phase = 'racing';
				},
				onTick: (b: BoardEntry[]) => {
					board = b;
				},
				onResult: (r: RunResult) => {
					clearGradingTimer();
					result = r;
					phase = 'result';
					if (enrollment) enrollment = { ...enrollment, creditsLeft: r.creditsLeft };
					cleanup();
				},
				onError: (code) => {
					clearGradingTimer();
					error = code;
					phase = 'idle';
					cleanup();
				},
				onClose: () => {
					if (phase === 'grading' || phase === 'racing') {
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
			cleanup();
		}
	}

	function startCountdown(startsAt: number) {
		stopCountdown();
		const tick = () => {
			countdownLeft = Math.max(0, Math.ceil((startsAt - Date.now()) / 1000));
		};
		tick();
		countdownTimer = setInterval(tick, 100);
	}
	function stopCountdown() {
		if (countdownTimer) clearInterval(countdownTimer);
		countdownTimer = null;
	}

	function cleanup() {
		stopCountdown();
		clearGradingTimer();
		client?.close();
		client = null;
	}

	function submitRun() {
		if (phase !== 'racing' || !client) return;
		phase = 'grading';
		client.done();
		clearGradingTimer();
		gradingTimer = setTimeout(() => {
			if (phase === 'grading') {
				error = 'Grading timed out. Please try again.';
				phase = 'idle';
				cleanup();
			}
		}, 15000);
	}

	function recordKey(key: string) {
		if (key === SKIP_WORD_KEY) client?.recordSkipWord();
		else client?.recordKey(key);
	}

	onDestroy(() => {
		cleanup();
	});
</script>

<svelte:window onbeforeunload={phase === 'racing' || phase === 'grading' ? (e) => e.preventDefault() : undefined} />

<Modal bind:open={confirmQuit} title="Quit?">
	<p>Leaving will forfeit this run.</p>
	<p class="muted">Credits left: <strong>{creditsLeft}</strong></p>
	{#snippet footer()}
		<button onclick={cancelQuit}>Keep racing</button>
		<button class="primary" onclick={doQuit}>Quit</button>
	{/snippet}
</Modal>

<div class="head">
	<h1>{competition.name} — Heat</h1>
	<span class="status status-{competition.status}">{competition.status}</span>
</div>

{#if error}<p class="err">Error: {error}</p>{/if}

{#if !enrollment}
	<div class="card">
		<p>Join to receive {competition.attempts} attempt(s).</p>
		<button class="primary" onclick={enroll}>Join competition</button>
	</div>
{:else}
	<p class="muted">
		Credits left: <strong>{creditsLeft}</strong> / {enrollment.creditsTotal} ·
		<a href="/c/{data.code}/leaderboard">Leaderboard →</a>
	</p>

	{#if phase === 'lobby'}
		<div class="card center">
			<h2>Waiting for racers…</h2>
			{#if lobby}<p class="muted">{lobby.players} / {lobby.size} in lobby</p>{/if}
			<p class="muted">The race starts when the lobby fills or after a short wait.</p>
		</div>
	{:else if phase === 'countdown'}
		<div class="card center">
			<div class="count">{countdownLeft || 'Go!'}</div>
			<p class="muted">Get ready…</p>
		</div>
	{:else if phase === 'racing' || phase === 'grading'}
		<div class="live">
			<div class="prompt-col">
				<TypingStage {prompt} {durationMs} grading={phase === 'grading'} label="LIVE RACE" keyboardHeight={350} onkey={recordKey} ondone={submitRun} />
			</div>
			<div class="board">
				<h3>Live</h3>
				{#each board as e (e.playerId)}
					<div class="row"><span class="pos">{e.pos}</span> {e.name} <span class="wpm">{e.wpm} wpm</span></div>
				{/each}
			</div>
		</div>
	{:else if phase === 'result' && result}
		<div class="card result">
			<h2>Result</h2>
			<div class="metrics">
				<div><span class="big">{result.wpm}</span><span class="lbl">wpm</span></div>
				<div><span class="big">{Math.round(result.acc * 100)}%</span><span class="lbl">accuracy</span></div>
				<div><span class="big">{result.score}</span><span class="lbl">score</span></div>
			</div>
			<p class="verdict verdict-{result.verdict}">{result.verdict}</p>
			<a class="analysis-link" href="/c/{data.code}/attempts/{result.raceId}">Analyze run →</a>
		</div>
	{/if}

	{#if canRace}
		<button class="primary big-btn" onclick={race}>{phase === 'result' ? 'Race again' : 'Race'}</button>
	{:else if creditsLeft === 0 && phase === 'idle'}
		<p class="muted">No credits left.</p>
	{/if}
{/if}

<style>
	.head {
		display: flex;
		gap: 1rem;
		align-items: center;
	}
	.center {
		text-align: center;
	}
	.count {
		font-size: 4rem;
		color: var(--accent);
		font-weight: 700;
	}
	.live {
		display: grid;
		grid-template-columns: 2fr 1fr;
		gap: 1rem;
		margin-top: 0.5rem;
	}
	.board {
		border-left: 1px solid var(--border);
		padding-left: 1rem;
	}
	.board .row {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		padding: 0.3rem 0;
	}
	.board .pos {
		color: var(--accent);
		width: 1.5rem;
	}
	.board .wpm {
		margin-left: auto;
		color: var(--muted);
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
	.verdict-rejected {
		color: var(--error);
	}
	.analysis-link {
		display: inline-block;
		margin-top: 0.25rem;
	}
	.big-btn {
		font-size: 1.1rem;
		padding: 0.7rem 1.5rem;
		margin-top: 1rem;
	}
	.status-open {
		color: var(--correct);
	}
	.err {
		color: var(--error);
	}
	@media (max-width: 700px) {
		.live { grid-template-columns: 1fr; }
		.board { border-left: 0; border-top: 1px solid var(--border); padding-left: 0; padding-top: 1rem; }
	}
</style>
