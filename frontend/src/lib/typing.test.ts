import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { applyTypingKey, type TypingState } from './typing';

interface ReplayVector {
	name: string;
	prompt: string;
	keystrokes: string[];
	expectedBuffer: string;
	expectedCorrect: number;
	expectedIncorrect: number;
}

const fixturesPath = resolve(
	dirname(fileURLToPath(import.meta.url)),
	'../../../testdata/replay_vectors.json'
);
const vectors: ReplayVector[] = JSON.parse(readFileSync(fixturesPath, 'utf8'));

describe('applyTypingKey golden replay vectors', () => {
	for (const vector of vectors) {
		it(vector.name, () => {
			const promptChars = Array.from(vector.prompt);
			let state: TypingState = { typed: [], skipped: new Set<number>() };
			for (const key of vector.keystrokes) {
				state = applyTypingKey(promptChars, state, key);
			}

			const typedBuffer = state.typed
				.map((ch, i) => (state.skipped.has(i) ? '\ufffd' : ch))
				.join('');

			let correct = 0;
			let incorrect = 0;
			for (let i = 0; i < state.typed.length; i++) {
				if (!state.skipped.has(i) && i < promptChars.length && state.typed[i] === promptChars[i]) {
					correct++;
				} else {
					incorrect++;
				}
			}

			expect(typedBuffer).toBe(vector.expectedBuffer);
			expect(correct).toBe(vector.expectedCorrect);
			expect(incorrect).toBe(vector.expectedIncorrect);
		});
	}
});
