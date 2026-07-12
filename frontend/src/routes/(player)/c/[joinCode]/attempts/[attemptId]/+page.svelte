<script lang="ts">
	import { onDestroy } from 'svelte';
	import type { AttemptKeystroke } from '$lib/types';
	import { SKIP_WORD_KEY } from '$lib/typing';

	let { data } = $props();
	const analytics = $derived(data.analytics);
	const promptChars = $derived(Array.from(analytics.prompt));
	let replayIndex = $state(0);
	let replaying = $state(false);
	let replaySpeed = $state(1);
	let replayTimer: ReturnType<typeof setTimeout> | null = null;

	function reconstruct(prompt: string, events: AttemptKeystroke[], end = events.length) {
		const expected = Array.from(prompt);
		const chars: string[] = [];
		for (let i = 0; i < end; i++) {
			const event = events[i];
			if (event.k === '\b') chars.pop();
			else if (event.k === SKIP_WORD_KEY) {
				if (chars.length === 0 || chars.length >= expected.length || expected[chars.length - 1] === ' ') continue;
				while (chars.length < expected.length && expected[chars.length] !== ' ') chars.push('\ufffd');
				if (chars.length < expected.length && expected[chars.length] === ' ') chars.push(' ');
			}
			else chars.push(...Array.from(event.k));
		}
		return chars;
	}

	const finalText = $derived(reconstruct(analytics.prompt, analytics.keystrokes));
	const replayText = $derived(reconstruct(analytics.prompt, analytics.keystrokes, replayIndex));
	const intervals = $derived(
		analytics.keystrokes.slice(1).map((event, index) => Math.max(0, event.t - analytics.keystrokes[index].t))
	);
	const meanInterval = $derived(
		intervals.length ? Math.round(intervals.reduce((sum, interval) => sum + interval, 0) / intervals.length) : 0
	);
	const medianInterval = $derived(median(intervals));
	const backspaces = $derived(analytics.keystrokes.filter((event) => event.k === '\b').length);
	const failedBatches = $derived(analytics.arrivals.filter((arrival) => !arrival.ok).length);
	const histogram = $derived(makeHistogram(intervals));
	const timeline = $derived(makeTimeline(analytics.keystrokes, analytics.prompt));
	const words = $derived(makeWords(promptChars, finalText));
	const errors = $derived(makeErrors(promptChars, finalText));

	function median(values: number[]) {
		if (!values.length) return 0;
		const sorted = [...values].sort((a, b) => a - b);
		const middle = Math.floor(sorted.length / 2);
		return Math.round(sorted.length % 2 ? sorted[middle] : (sorted[middle - 1] + sorted[middle]) / 2);
	}

	function makeHistogram(values: number[]) {
		const buckets = [
			{ label: '0-49', min: 0, max: 49, count: 0 },
			{ label: '50-99', min: 50, max: 99, count: 0 },
			{ label: '100-199', min: 100, max: 199, count: 0 },
			{ label: '200-499', min: 200, max: 499, count: 0 },
			{ label: '500-999', min: 500, max: 999, count: 0 },
			{ label: '1000+', min: 1000, max: Infinity, count: 0 }
		];
		for (const value of values) {
			const bucket = buckets.find((candidate) => value >= candidate.min && value <= candidate.max);
			if (bucket) bucket.count++;
		}
		const max = Math.max(1, ...buckets.map((bucket) => bucket.count));
		return buckets.map((bucket) => ({ ...bucket, percent: (bucket.count / max) * 100 }));
	}

	function makeTimeline(events: AttemptKeystroke[], prompt: string) {
		const promptRunes = Array.from(prompt);
		const buffer: string[] = [];
		const maxTime = Math.max(1000, events.at(-1)?.t ?? 0);
		const samples: { time: number; wpm: number; raw: number }[] = [];
		const errors: number[] = [];
		let eventIndex = 0;
		let peakWpm = 20;
		const sampleTimes: number[] = [];
		for (let time = 1000; time < maxTime; time += 1000) sampleTimes.push(time);
		sampleTimes.push(maxTime);
		for (const time of sampleTimes) {
			while (eventIndex < events.length && events[eventIndex].t <= time) {
				const event = events[eventIndex];
				if (event.k === '\b') buffer.pop();
				else if (event.k === SKIP_WORD_KEY) {
					if (buffer.length > 0 && buffer.length < promptRunes.length && promptRunes[buffer.length - 1] !== ' ') {
						errors.push(event.t);
						while (buffer.length < promptRunes.length && promptRunes[buffer.length] !== ' ') buffer.push('\ufffd');
						if (buffer.length < promptRunes.length && promptRunes[buffer.length] === ' ') buffer.push(' ');
					}
				} else {
					for (const char of Array.from(event.k)) {
						if (char !== promptRunes[buffer.length]) errors.push(event.t);
						buffer.push(char);
					}
				}
				eventIndex++;
			}
			const correct = buffer.reduce((count, char, position) => count + Number(char === promptRunes[position]), 0);
			const wpm = correct / 5 / (time / 60000);
			const rawChars = events.slice(0, eventIndex).filter((event) => event.t > time - 1000 && event.k !== '\b' && event.k !== SKIP_WORD_KEY).reduce((count, event) => count + Array.from(event.k).length, 0);
			const raw = rawChars * 12;
			peakWpm = Math.max(peakWpm, wpm, raw);
			samples.push({ time, wpm, raw });
		}
		const points = (value: 'wpm' | 'raw') => samples.map((sample) => `${((sample.time / maxTime) * 100).toFixed(2)},${(46 - (sample[value] / peakWpm) * 42).toFixed(2)}`).join(' ');
		return {
			wpmPoints: points('wpm'),
			rawPoints: points('raw'),
			errors: errors.map((time) => (time / maxTime) * 100),
			maxWpm: Math.round(peakWpm)
		};
	}

	function makeWords(prompt: string[], typed: string[]) {
		const out: { text: string; correct: number; incorrect: number; missing: number; state: string }[] = [];
		let start = 0;
		for (let index = 0; index <= prompt.length; index++) {
			if (index !== prompt.length && prompt[index] !== ' ') continue;
			if (index > start) {
				let correct = 0;
				let incorrect = 0;
				let missing = 0;
				for (let position = start; position < index; position++) {
					if (typed[position] === undefined) missing++;
					else if (typed[position] === prompt[position]) correct++;
					else incorrect++;
				}
				out.push({
					text: prompt.slice(start, index).join(''),
					correct,
					incorrect,
					missing,
					state: incorrect || missing ? 'bad' : 'ok'
				});
			}
			start = index + 1;
		}
		return out;
	}

	function makeErrors(prompt: string[], typed: string[]) {
		const out: { position: number; expected: string; typed: string }[] = [];
		const length = Math.max(prompt.length, typed.length);
		for (let index = 0; index < length; index++) {
			if (prompt[index] === typed[index]) continue;
			out.push({ position: index + 1, expected: prompt[index] ?? 'end', typed: typed[index] ?? 'missing' });
		}
		return out.slice(0, 24);
	}

	function replayClass(index: number) {
		if (index >= replayText.length) return index === replayText.length ? 'cursor' : '';
		return replayText[index] === promptChars[index] ? 'ok' : 'bad';
	}

	function clearReplay() {
		if (replayTimer) clearTimeout(replayTimer);
		replayTimer = null;
		replaying = false;
	}

	function playNext() {
		if (replayIndex >= analytics.keystrokes.length) {
			clearReplay();
			return;
		}
		const current = analytics.keystrokes[replayIndex];
		const previous = analytics.keystrokes[replayIndex - 1];
		const delay = Math.max(8, Math.min(800, current.t - (previous?.t ?? 0)) / replaySpeed);
		replayTimer = setTimeout(() => {
			replayIndex++;
			playNext();
		}, delay);
	}

	function toggleReplay() {
		if (replaying) {
			clearReplay();
			return;
		}
		if (replayIndex >= analytics.keystrokes.length) replayIndex = 0;
		replaying = true;
		playNext();
	}

	function stepReplay(amount: number) {
		clearReplay();
		replayIndex = Math.max(0, Math.min(analytics.keystrokes.length, replayIndex + amount));
	}

	function setReplaySpeed(speed: number) {
		replaySpeed = speed;
		if (!replaying) return;
		if (replayTimer) clearTimeout(replayTimer);
		playNext();
	}

	function duration(value: number) {
		const seconds = Math.floor(value / 1000);
		return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;
	}

	onDestroy(clearReplay);
</script>

<svelte:head><title>Run analytics</title></svelte:head>

<a class="back" href="/c/{data.code}">← Competition</a>

<div class="head">
	<div>
		<p class="eyebrow">POST-RUN ANALYTICS</p>
		<h1>Run analysis</h1>
	</div>
	<span class="verdict verdict-{analytics.verdict}">{analytics.verdict}</span>
</div>

<section class="metrics">
	<div><strong>{analytics.wpm.toFixed(1)}</strong><span>WPM</span></div>
	<div><strong>{Math.round(analytics.accuracy * 100)}%</strong><span>accuracy</span></div>
	<div><strong>{analytics.score.toFixed(1)}</strong><span>score</span></div>
	<div><strong>{analytics.auditAvailable ? duration(analytics.durationMs) : '—'}</strong><span>typing time</span></div>
	<div><strong>{analytics.auditAvailable ? analytics.correctChars : '—'}</strong><span>correct</span></div>
	<div><strong>{analytics.auditAvailable ? analytics.incorrectChars : '—'}</strong><span>final errors</span></div>
</section>

	{#if analytics.reasons?.length}
	<p class="reasons">{analytics.reasons.join(' · ')}</p>
{/if}

{#if !analytics.auditAvailable}
	<section class="card unavailable">
		<h2>Detailed analytics unavailable</h2>
		<p class="muted">This run was committed, but its audit stream was not retained. The summary above is still the recorded result.</p>
	</section>
{:else}
	<section class="grid top-grid">
		<div class="card timeline">
			<div class="section-head"><h2>Typing pace</h2><span>{timeline.maxWpm} peak WPM</span></div>
			<div class="legend"><span class="wpm">WPM</span><span class="raw">raw</span><span class="error">errors</span></div>
			<svg viewBox="0 0 100 48" preserveAspectRatio="none" role="img" aria-label="WPM, raw WPM, and typing errors over time">
				<line x1="0" y1="46" x2="100" y2="46" />
				<polyline class="raw-line" points={timeline.rawPoints} />
				<polyline class="wpm-line" points={timeline.wpmPoints} />
				{#each timeline.errors as x}<line class="error-mark" x1={x} y1="44" x2={x} y2="48" />{/each}
			</svg>
			<div class="axis"><span>start</span><span>{duration(analytics.durationMs)}</span></div>
		</div>

		<div class="card rhythm">
			<div class="section-head"><h2>Rhythm</h2><span>{analytics.keystrokes.length} events</span></div>
			<div class="rhythm-stats"><span><strong>{meanInterval}ms</strong> average</span><span><strong>{medianInterval}ms</strong> median</span><span><strong>{backspaces}</strong> backspaces</span></div>
			<div class="histogram">
				{#each histogram as bucket}
					<div class="bar-wrap"><div class="bar" style="height:{bucket.percent}%" title={`${bucket.count} intervals`}></div><span>{bucket.label}</span></div>
				{/each}
			</div>
		</div>
	</section>

	<section class="card replay">
		<div class="section-head"><h2>Keystroke replay</h2><span>{replayIndex} / {analytics.keystrokes.length}</span></div>
		<div class="replay-prompt">
			{#each promptChars as char, index (index)}<span class={replayClass(index)}>{char}</span>{/each}
		</div>
		<div class="controls">
			<button onclick={() => stepReplay(-1)} disabled={replayIndex === 0}>Previous</button>
			<button class="primary" onclick={toggleReplay}>{replaying ? 'Pause' : replayIndex >= analytics.keystrokes.length ? 'Replay again' : 'Play'}</button>
			<button onclick={() => stepReplay(1)} disabled={replayIndex >= analytics.keystrokes.length}>Next</button>
			<button class:active={replaySpeed === 1} onclick={() => setReplaySpeed(1)}>1x</button>
			<button class:active={replaySpeed === 2} onclick={() => setReplaySpeed(2)}>2x</button>
			<button class:active={replaySpeed === 4} onclick={() => setReplaySpeed(4)}>4x</button>
		</div>
	</section>

	<section class="card">
		<div class="section-head"><h2>Word accuracy</h2><span>{words.filter((word) => word.state === 'ok').length} / {words.length} clean words</span></div>
		<div class="words">
			{#each words as word}
				<span class="word {word.state}" title={`${word.correct} correct, ${word.incorrect} incorrect, ${word.missing} missing`}>{word.text}</span>
			{/each}
		</div>
	</section>

	<section class="grid bottom-grid">
		<div class="card">
			<div class="section-head"><h2>Final mismatches</h2><span>{Math.max(0, Math.max(promptChars.length, finalText.length) - analytics.correctChars)} total</span></div>
			{#if errors.length}
				<div class="errors">
					{#each errors as error}
						<div><span>#{error.position}</span><code>{error.expected}</code><b>→</b><code>{error.typed}</code></div>
					{/each}
				</div>
			{:else}<p class="muted">No final mismatches.</p>{/if}
		</div>

		<div class="card arrival">
			<div class="section-head"><h2>Run delivery</h2><span>{analytics.arrivals.length} batches</span></div>
			<p><strong class:good={failedBatches === 0} class:bad={failedBatches > 0}>{failedBatches === 0 ? 'All batches verified' : `${failedBatches} batch issue${failedBatches === 1 ? '' : 's'}`}</strong></p>
			<p class="muted">The server checks timing envelopes for each transmitted key batch.</p>
		</div>
	</section>
{/if}

<style>
	.back { display: inline-block; margin-bottom: 1rem; }
	.head, .section-head, .axis, .controls { display: flex; align-items: center; justify-content: space-between; gap: 1rem; }
	.head { margin-bottom: 1.25rem; }
	.eyebrow { color: var(--accent); font-size: 0.75rem; letter-spacing: 0.12em; margin: 0 0 0.25rem; }
	h1, h2 { margin: 0; }
	h1 { font-size: 1.8rem; }
	h2 { font-size: 1rem; }
	.verdict { text-transform: capitalize; font-weight: 700; }
	.verdict-accepted, .good { color: var(--correct); }
	.verdict-flagged { color: var(--accent); }
	.verdict-rejected, .bad { color: var(--error); }
	.metrics { display: grid; grid-template-columns: repeat(auto-fit, minmax(120px, 1fr)); gap: 1px; background: var(--border); border: 1px solid var(--border); border-radius: var(--radius); overflow: hidden; }
	.metrics div { background: var(--surface); padding: 1rem; }
	.metrics strong, .metrics span { display: block; }
	.metrics strong { color: var(--accent); font-size: 1.5rem; }
	.metrics span, .section-head > span, .axis, .rhythm-stats, .muted { color: var(--muted); font-size: 0.82rem; }
	.reasons { color: var(--accent); }
	.grid { display: grid; gap: 1rem; margin-top: 1rem; }
	.top-grid { grid-template-columns: 1.35fr 1fr; }
	.bottom-grid { grid-template-columns: 1.35fr 1fr; }
	.card { margin-top: 1rem; }
	.grid .card { margin-top: 0; }
	.timeline svg { display: block; width: 100%; height: 150px; margin-top: 1rem; overflow: visible; }
	.timeline line { stroke: var(--border); stroke-width: 0.8; }
	.legend { display: flex; gap: 0.8rem; margin-top: 0.6rem; color: var(--muted); font-size: 0.75rem; }
	.legend span::before { content: ''; display: inline-block; width: 0.8rem; margin-right: 0.35rem; border-top: 2px solid currentColor; vertical-align: middle; }
	.legend .wpm { color: var(--accent); }
	.legend .raw { color: var(--muted); }
	.legend .raw::before { border-top-style: dashed; }
	.legend .error { color: var(--error); }
	.legend .error::before { height: 0.8rem; width: 0; border-top: 0; border-left: 2px solid currentColor; }
	.timeline polyline { fill: none; stroke-width: 1.2; vector-effect: non-scaling-stroke; }
	.timeline .wpm-line { stroke: var(--accent); }
	.timeline .raw-line { stroke: var(--muted); stroke-dasharray: 3 2; }
	.timeline .error-mark { stroke: var(--error); stroke-width: 1.3; vector-effect: non-scaling-stroke; }
	.axis { margin-top: 0.2rem; }
	.rhythm-stats { display: grid; grid-template-columns: repeat(3, 1fr); gap: 0.75rem; margin-top: 1rem; }
	.rhythm-stats strong { color: var(--text); display: block; font-size: 1rem; }
	.histogram { display: flex; align-items: end; height: 110px; gap: 0.5rem; margin-top: 1rem; }
	.bar-wrap { display: grid; grid-template-rows: 1fr auto; flex: 1; height: 100%; min-width: 0; gap: 0.4rem; }
	.bar { align-self: end; min-height: 2px; background: var(--accent); }
	.bar-wrap span { color: var(--muted); font-size: 0.65rem; text-align: center; white-space: nowrap; }
	.replay-prompt { color: var(--muted); font-size: 1.15rem; line-height: 2rem; margin: 1rem 0; min-height: 4rem; user-select: none; }
	.replay-prompt .ok { color: var(--correct); }
	.replay-prompt .bad { color: var(--error); text-decoration: underline; }
	.replay-prompt .cursor { position: relative; }
	.replay-prompt .cursor::after { content: ''; position: absolute; left: 0; top: 0; width: 2px; height: 1.4em; background: var(--accent); }
	.controls { justify-content: flex-start; }
	.controls button.active { border-color: var(--accent); color: var(--accent); }
	.words { display: flex; flex-wrap: wrap; gap: 0.45rem; margin-top: 1rem; }
	.word { border: 1px solid var(--border); border-radius: 999px; padding: 0.25rem 0.5rem; }
	.word.ok { color: var(--correct); }
	.word.bad { color: var(--error); border-color: color-mix(in srgb, var(--error) 55%, var(--border)); }
	.errors { display: grid; grid-template-columns: repeat(auto-fit, minmax(120px, 1fr)); gap: 0.5rem; margin-top: 1rem; }
	.errors div { background: var(--surface-2); padding: 0.45rem; border-radius: 4px; display: flex; gap: 0.45rem; align-items: center; }
	.errors span { color: var(--muted); font-size: 0.75rem; }
	.errors code { color: var(--error); }
	.arrival p { margin-bottom: 0; }
	.unavailable { margin-top: 1rem; }
	@media (max-width: 700px) {
		.top-grid, .bottom-grid { grid-template-columns: 1fr; }
		.head { align-items: flex-start; }
		.metrics strong { font-size: 1.25rem; }
		.replay-prompt { max-height: 8rem; overflow: hidden; }
	}
</style>
