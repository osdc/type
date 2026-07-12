export const SKIP_WORD_KEY = '\ue000';

export interface TypingState {
	typed: string[];
	skipped: Set<number>;
}

export function applyTypingKey(prompt: string[], state: TypingState, key: string): TypingState {
	if (key === '\b') {
		if (state.typed.length === 0) return state;
		const typed = state.typed.slice(0, -1);
		const skipped = new Set([...state.skipped].filter((index) => index < typed.length));
		return { typed, skipped };
	}
	if (key === SKIP_WORD_KEY) {
		if (!isWordSkip(prompt, state.typed.length, ' ')) return state;
		const typed = [...state.typed];
		const skipped = new Set(state.skipped);
		while (typed.length < prompt.length && prompt[typed.length] !== ' ') {
			skipped.add(typed.length);
			typed.push(prompt[typed.length]);
		}
		if (typed.length < prompt.length && prompt[typed.length] === ' ') {
			typed.push(' ');
		}
		return { typed, skipped };
	}
	return { typed: [...state.typed, key], skipped: new Set(state.skipped) };
}

export function isWordSkip(prompt: string[], position: number, key: string) {
	return key === ' ' && position > 0 && position < prompt.length && prompt[position - 1] !== ' ' && prompt[position] !== ' ';
}
