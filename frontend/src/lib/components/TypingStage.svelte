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
		onkey,
		ondone
	}: {
		prompt: string;
		durationMs?: number;
		grading?: boolean;
		label?: string;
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
	let keyboardTheme = $state<KeyThemeName>(savedKeyTheme());
	let focused = $state(false);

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

	function savedKeyTheme(): KeyThemeName {
		const v = localStorage.getItem('key-theme');
		return v && v in keyThemes ? (v as KeyThemeName) : 'dolch';
	}

	$effect(() => localStorage.setItem('key-theme', keyboardTheme));
	$effect(() => {
		document.documentElement.classList.toggle('focus', focused);
		return () => document.documentElement.classList.remove('focus');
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
		focused = false;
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
		focused = true;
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

<svelte:window onkeydown={onKeydown} onmousemove={() => (focused = false)} />

<div class="typing-stage wide">
	<div class="stage-bar">
		<div>
			<span class="stage-kicker focus-hide">{label}</span>
			{#if isTimeMode}<strong class:low={timeStarted && timeLeft <= 5}>{timeStarted ? `${timeLeft}s` : 'ready'}</strong>{/if}
		</div>
		<label class="theme-picker focus-hide">
			<span class="palette" aria-label={`${activeTheme.label} palette`}>{#each [activeTheme.swatches.base.background, activeTheme.swatches.mods.background, activeTheme.accent, activeTheme.active.background] as color}<i style:background={color}></i>{/each}</span>
			Keyboard
			<select bind:value={keyboardTheme}>{#each Object.entries(keyThemes) as [value, theme]}<option {value}>{theme.label}</option>{/each}</select>
		</label>
	</div>
	<div class="prompt" class:grading bind:this={promptEl}>
		{#each promptChars as ch, i (i)}<span data-char-index={i} class={charClass(i)}>{ch}</span>{/each}
		<i class="typing-caret" style="transform:translate3d({cursorX}px,{cursorY}px,0);height:{cursorHeight}px"></i>
	</div>
	<div class="keyboard-well" style:--kb-bg={activeTheme.stage} style:--kb-glow={activeTheme.stageGlow}>
		<KeySimKeyboard bind:this={keyboard} theme={keyboardTheme} class="kb" />
	</div>
</div>

<style>
	.typing-stage {
		margin-top: 1rem;
	}
	.stage-bar {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		min-height: 2.5rem;
	}
	.stage-kicker {
		display: block;
		color: var(--accent);
		font-size: 0.67rem;
		font-weight: 700;
		letter-spacing: 0.14em;
	}
	.stage-bar strong {
		display: block;
		margin-top: 0.25rem;
		font-size: 1.6rem;
		color: var(--accent);
		font-variant-numeric: tabular-nums;
	}
	.stage-bar strong.low {
		color: var(--error);
	}
	.theme-picker {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		color: var(--muted);
		font-size: 0.75rem;
	}
	.theme-picker select {
		padding: 0.35rem 0.5rem;
	}
	.palette {
		display: inline-flex;
		overflow: hidden;
		border: 1px solid var(--border);
		border-radius: 999px;
	}
	.palette i {
		display: block;
		width: 0.6rem;
		height: 0.6rem;
	}
	.prompt {
		position: relative;
		font-size: 1.75rem;
		line-height: 2.8rem;
		max-height: 8.4rem;
		overflow: hidden;
		color: var(--muted);
		margin: 1rem 0 1.25rem;
		user-select: none;
	}
	.prompt.grading {
		opacity: 0.6;
	}
	.prompt .ok {
		color: var(--text);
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
	}
	.keyboard-well {
		border-radius: 18px;
		overflow: hidden;
		background: radial-gradient(ellipse at 50% 100%, var(--kb-glow), transparent 65%), var(--kb-bg);
	}
	.keyboard-well :global(.kb) {
		height: clamp(320px, calc(100vh - 330px), 600px);
	}
	@media (max-width: 600px) {
		.prompt {
			font-size: 1.2rem;
			line-height: 2rem;
			max-height: 6rem;
		}
		.keyboard-well :global(.kb) {
			height: 240px;
		}
	}
</style>
