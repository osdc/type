<script lang="ts">
	import { onDestroy } from 'svelte';
	import { api } from '$lib/api';
	import {
		RunClient,
		type RaceInfo,
		type RunResult,
		type LobbyInfo,
		type BoardEntry
	} from '$lib/runclient';
	import type { EnrollmentView } from '$lib/types';

	let { data } = $props();

	let competition = $state(data.competition);
	let enrollment = $state<EnrollmentView | undefined>(data.enrollment);

	type Phase = 'idle' | 'lobby' | 'countdown' | 'racing' | 'grading' | 'result';
	let phase = $state<Phase>('idle');
	let error = $state('');

	let lobby = $state<LobbyInfo | null>(null);
	let countdownLeft = $state(0);
	let prompt = $state('');
	let typed = $state<string[]>([]);
	let board = $state<BoardEntry[]>([]);
	let result = $state<RunResult | null>(null);

	let client: RunClient | null = null;
	let countdownTimer: ReturnType<typeof setInterval> | null = null;

	const creditsLeft = $derived(enrollment?.creditsLeft ?? 0);
	const promptChars = $derived([...prompt]);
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
		typed = [];
		board = [];
		phase = 'lobby';
		try {
			client = new RunClient({
				onLobby: (l: LobbyInfo) => {
					lobby = l;
					if (phase !== 'countdown' && phase !== 'racing') phase = 'lobby';
				},
				onRace: (r: RaceInfo) => {
					prompt = r.prompt;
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
					result = r;
					phase = 'result';
					if (enrollment) enrollment = { ...enrollment, creditsLeft: r.creditsLeft };
					cleanup();
				},
				onError: (code) => {
					error = code;
					phase = 'idle';
					cleanup();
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
		client?.close();
		client = null;
	}

	function onKeydown(e: KeyboardEvent) {
		if (phase !== 'racing' || !client) return;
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

	onDestroy(cleanup);
</script>

<svelte:window onkeydown={onKeydown} />

<a href="/c/{data.code}" class="back">← Back</a>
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
			<div class="prompt" class:grading={phase === 'grading'}>
				{#each promptChars as ch, i (i)}<span class={charClass(i)}>{ch}</span>{/each}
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
		</div>
	{/if}

	{#if canRace}
		<button class="primary big-btn" onclick={race}>{phase === 'result' ? 'Race again' : 'Race'}</button>
	{:else if creditsLeft === 0 && phase === 'idle'}
		<p class="muted">No credits left.</p>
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
		gap: 1.5rem;
		margin-top: 1rem;
	}
	.prompt {
		font-size: 1.4rem;
		line-height: 2.3rem;
		color: var(--muted);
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
</style>
