<script lang="ts" module>
	export interface TypingOutcome {
		typed: string[];
		skipped: Set<number>;
		elapsedMs: number;
	}
</script>

<script lang="ts">
	import { onDestroy } from 'svelte';
	import { KeySimKeyboard } from '$lib/keysim';
	import { keyThemes, type KeyThemeName } from '$lib/keysim/themes';
	import { applyTypingKey, isWordSkip, SKIP_WORD_KEY } from '$lib/typing';

	let {
		prompt,
		durationMs = 0,
		grading = false,
		label = 'LIVE INPUT',
		keyboardHeight = 390,
		onkey,
		ondone
	}: {
		prompt: string;
		durationMs?: number;
		grading?: boolean;
		label?: string;
		keyboardHeight?: number;
		onkey?: (key: string) => void;
		ondone: (outcome: TypingOutcome) => void;
	} = $props();

	let typed = $state<string[]>([]);
	let skipped = $state<Set<number>>(new Set());
	let visibleLength = $state(0);
	let timeLeft = $state(0);
	let timeStarted = $state(false);
	let promptEl = $state<HTMLDivElement | null>(null);
	let cursorX = $state(0);
	let cursorY = $state(0);
	let cursorHeight = $state(0);
	let keyboard = $state<typeof KeySimKeyboard.prototype | null>(null);
	let keyboardTheme = $state<KeyThemeName>('dolch');

	let skipAnimating = false;
	let skipFrame = 0;
	let cursorFrame = 0;
	let raceTimer: ReturnType<typeof setTimeout> | null = null;
	let tickTimer: ReturnType<typeof setInterval> | null = null;
	let firstKeyAt = 0;
	let lastKeyAt = 0;
	let finished = false;

	const promptChars = $derived([...prompt]);
	const isTimeMode = $derived(durationMs > 0);
	const activeTheme = $derived(keyThemes[keyboardTheme]);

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

	function clearTimers() {
		if (raceTimer) clearTimeout(raceTimer);
		if (tickTimer) clearInterval(tickTimer);
		raceTimer = null;
		tickTimer = null;
	}

	function clearSkipAnimation() {
		if (skipFrame) cancelAnimationFrame(skipFrame);
		skipFrame = 0;
		skipAnimating = false;
	}

	function finish() {
		if (finished) return;
		finished = true;
		clearSkipAnimation();
		clearTimers();
		const elapsedMs = isTimeMode ? durationMs : lastKeyAt - firstKeyAt;
		ondone({ typed, skipped, elapsedMs });
	}

	function startClock() {
		const now = performance.now();
		lastKeyAt = now;
		if (firstKeyAt) return;
		firstKeyAt = now;
		if (!isTimeMode) return;
		timeStarted = true;
		const deadline = Date.now() + durationMs;
		timeLeft = Math.ceil(durationMs / 1000);
		tickTimer = setInterval(() => {
			timeLeft = Math.max(0, Math.ceil((deadline - Date.now()) / 1000));
		}, 200);
		raceTimer = setTimeout(finish, durationMs);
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
			if (!isTimeMode && typed.length >= promptChars.length) finish();
		};
		skipFrame = requestAnimationFrame(frame);
	}

	function press(key: string) {
		startClock();
		const before = typed.length;
		const next = applyTypingKey(promptChars, { typed, skipped }, key);
		typed = next.typed;
		skipped = next.skipped;
		onkey?.(key);
		if (key === SKIP_WORD_KEY) {
			animateSkip(before, typed.length);
			return;
		}
		visibleLength = typed.length;
		if (!isTimeMode && typed.length >= promptChars.length) finish();
	}

	function onKeydown(e: KeyboardEvent) {
		if (grading || finished) return;
		if (!e.isTrusted || e.metaKey || e.ctrlKey || e.altKey) return;
		if (skipAnimating) {
			clearSkipAnimation();
			visibleLength = typed.length;
		}
		keyboard?.highlight(e.code);
		if (e.key === 'Backspace') {
			e.preventDefault();
			if (typed.length > 0) press('\b');
		} else if (e.key === ' ') {
			e.preventDefault();
			if (isWordSkip(promptChars, typed.length, e.key)) press(SKIP_WORD_KEY);
		} else if (e.key.length === 1) {
			e.preventDefault();
			press(e.key);
		}
	}

	function charClass(i: number): string {
		if (i >= visibleLength) return i === visibleLength ? 'cur' : '';
		if (skipped.has(i)) return 'bad';
		return typed[i] === promptChars[i] ? 'ok' : 'bad';
	}

	onDestroy(() => {
		if (cursorFrame) cancelAnimationFrame(cursorFrame);
		clearSkipAnimation();
		clearTimers();
	});
</script>

<svelte:window onkeydown={onKeydown} />

<div class="typing-stage" style:--stage-bg={activeTheme.stage} style:--stage-glow={activeTheme.stageGlow} style:--stage-text={activeTheme.text} style:--stage-muted={activeTheme.muted} style:--stage-accent={activeTheme.accent} style:--stage-correct={activeTheme.correct} style:--stage-error={activeTheme.error} style:--stage-caret={activeTheme.caret}>
	<div class="stage-bar">
		<div><span class="stage-kicker">{label}</span>{#if isTimeMode}<strong class:low={timeStarted && timeLeft <= 5}>{timeStarted ? `${timeLeft}s` : 'ready'}</strong>{/if}</div>
		<label class="theme-picker"><span class="palette" aria-label={`${activeTheme.label} palette`}>{#each [activeTheme.swatches.base.background, activeTheme.swatches.mods.background, activeTheme.accent, activeTheme.active.background] as color}<i style:background={color}></i>{/each}</span>Theme <select bind:value={keyboardTheme}>{#each Object.entries(keyThemes) as [value, theme]}<option value={value}>{theme.label}</option>{/each}</select></label>
	</div>
	<div class="prompt" class:grading class:scroll={isTimeMode} bind:this={promptEl}>
		{#each promptChars as ch, i (i)}<span data-char-index={i} class={charClass(i)}>{ch}</span>{/each}
		<i class="typing-caret" style="transform:translate3d({cursorX}px,{cursorY}px,0);height:{cursorHeight}px"></i>
	</div>
	<div class="keyboard-well"><KeySimKeyboard bind:this={keyboard} theme={keyboardTheme} height={keyboardHeight} /></div>
</div>

<style>
	.prompt {
		position: relative;
		font-size: 1.2rem;
		line-height: 2rem;
		letter-spacing: 0.5px;
		color: var(--stage-muted);
		margin: 0.8rem 0 0;
		user-select: none;
	}
	.prompt.scroll {
		max-height: 6rem;
		overflow-y: hidden;
	}
	.prompt.grading {
		opacity: 0.6;
	}
	.prompt .ok {
		color: var(--stage-correct);
	}
	.prompt .bad {
		color: var(--stage-error);
		text-decoration: underline;
	}
	.typing-caret {
		position: absolute;
		left: 0;
		top: 0;
		width: 2px;
		background: var(--stage-caret);
		pointer-events: none;
		transition: transform 72ms linear, height 72ms linear;
		will-change: transform, height;
	}
	.typing-stage { --stage-bg: var(--surface); --stage-glow: var(--surface-2); --stage-text: var(--text); --stage-muted: var(--muted); --stage-accent: var(--accent); --stage-correct: var(--correct); --stage-error: var(--error); --stage-caret: var(--accent); position: relative; overflow: hidden; margin-top: 1rem; padding: clamp(1rem, 3vw, 2rem); border: 1px solid color-mix(in srgb, var(--stage-accent) 28%, transparent); border-radius: 18px; background: radial-gradient(ellipse at 50% 100%, var(--stage-glow), transparent 60%), var(--stage-bg); box-shadow: inset 0 1px rgba(255,255,255,.08), 0 24px 60px rgba(0,0,0,.3); }
	.stage-bar { display: flex; align-items: center; justify-content: space-between; gap: 1rem; color: var(--stage-text); }
	.stage-kicker { display: block; color: var(--stage-accent); font-size: .67rem; font-weight: 700; letter-spacing: .14em; }
	.stage-bar strong { display: block; margin-top: .25rem; font-size: 1.45rem; font-variant-numeric: tabular-nums; }
	.stage-bar strong.low { color: var(--stage-error); }
	.theme-picker { display: flex; align-items: center; gap: .5rem; color: var(--stage-muted); font-size: .75rem; }
	.theme-picker select { padding: .35rem .5rem; color: var(--stage-text); background: color-mix(in srgb, var(--stage-bg) 72%, white); border-color: color-mix(in srgb, var(--stage-accent) 35%, transparent); }
	.palette { display: inline-flex; overflow: hidden; border: 1px solid color-mix(in srgb, var(--stage-text) 28%, transparent); border-radius: 999px; }
	.palette i { display: block; width: .6rem; height: .6rem; }
	.keyboard-well { margin: 1rem -1rem -1.4rem; min-height: 260px; }
	@media (max-width: 600px) {
		.typing-stage { margin-inline: -0.5rem; padding: 1rem; border-radius: 12px; }
		.keyboard-well { margin-inline: -1rem; }
		.prompt { font-size: 1rem; line-height: 1.75rem; }
	}
</style>
