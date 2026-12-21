// WebSocket client for a typing run. Captures keystrokes with a local monotonic
// clock (performance.now() from the "go" signal), batches them (every 150ms or
// 12 keys, per the wire protocol), and surfaces race/result/error via callbacks.

export interface RaceInfo {
	raceId: string;
	prompt: string;
	startsAt: number;
	/** Fixed run length in ms for time mode; 0 for fixed-words mode. */
	durationMs: number;
	mode: string;
}

export interface RunResult {
	raceId: string;
	wpm: number;
	acc: number;
	score: number;
	verdict: string;
	reasons?: string[];
	refunded?: boolean;
	creditsLeft: number;
}

export interface LobbyInfo {
	heatId: string;
	players: number;
	size: number;
}

export interface BoardEntry {
	playerId: string;
	name: string;
	pos: number;
	wpm: number;
}

interface Keystroke {
	k: string;
	t: number;
}

export interface RunHandlers {
	onRace?: (race: RaceInfo) => void;
	/** Fired at the synchronized "go" (after any countdown). Enable input here. */
	onStart?: () => void;
	onResult?: (result: RunResult) => void;
	onLobby?: (lobby: LobbyInfo) => void;
	onTick?: (board: BoardEntry[]) => void;
	onError?: (code: string, message?: string) => void;
	onClose?: () => void;
}

const BATCH_MS = 150;
const BATCH_KEYS = 12;
export const SKIP_WORD_KEY = '\ue000';

export class RunClient {
	private ws: WebSocket | null = null;
	private handlers: RunHandlers;
	private goTime = 0;
	private raceId = '';
	private seq = 0;
	private buffer: Keystroke[] = [];
	private flushTimer: ReturnType<typeof setTimeout> | null = null;

	constructor(handlers: RunHandlers) {
		this.handlers = handlers;
	}

	/** Open the WebSocket. Resolves once connected. */
	connect(): Promise<void> {
		return new Promise((resolve, reject) => {
			const proto = location.protocol === 'https:' ? 'wss' : 'ws';
			const ws = new WebSocket(`${proto}://${location.host}/ws`);
			this.ws = ws;
			ws.onopen = () => resolve();
			ws.onerror = () => reject(new Error('websocket error'));
			ws.onclose = () => this.handlers.onClose?.();
			ws.onmessage = (ev) => this.onMessage(ev);
		});
	}

	private started = false;

	private onMessage(ev: MessageEvent) {
		const msg = JSON.parse(ev.data);
		switch (msg.type) {
			case 'lobby':
				this.handlers.onLobby?.(msg as LobbyInfo);
				break;
			case 'race': {
				this.raceId = msg.raceId;
				this.seq = 0;
				this.started = false;
				this.handlers.onRace?.(msg as RaceInfo);
				// Align "go" with the server's startsAt (handles the heat countdown).
				const delay = msg.startsAt - Date.now();
				if (delay > 5) {
					setTimeout(() => this.start(), delay);
				} else {
					this.start();
				}
				break;
			}
			case 'tick':
				this.handlers.onTick?.(msg.board as BoardEntry[]);
				break;
			case 'result':
				this.handlers.onResult?.(msg as RunResult);
				break;
			case 'err':
				this.handlers.onError?.(msg.code, msg.message);
				break;
		}
	}

	private start() {
		this.goTime = performance.now();
		this.started = true;
		this.handlers.onStart?.();
	}

	/** Request a run for a competition. */
	join(competitionId: string, idempotencyKey: string) {
		this.send({ type: 'join', competitionId, idempotencyKey });
	}

	practice(practiceType: string, practiceValue: number) {
		this.send({ type: 'join', practiceType, practiceValue });
	}

	/** Record one captured key ("\b" for backspace), timestamped and batched. */
	recordKey(k: string) {
		if (!this.started) return; // ignore input before "go"
		const t = Math.round(performance.now() - this.goTime);
		this.buffer.push({ k, t });
		if (this.buffer.length >= BATCH_KEYS) {
			this.flush();
		} else if (!this.flushTimer) {
			this.flushTimer = setTimeout(() => this.flush(), BATCH_MS);
		}
	}

	recordSkipWord() {
		this.recordKey(SKIP_WORD_KEY);
	}

	private flush() {
		if (this.flushTimer) {
			clearTimeout(this.flushTimer);
			this.flushTimer = null;
		}
		if (this.buffer.length === 0) return;
		const ks = this.buffer;
		this.buffer = [];
		this.send({ type: 'keys', raceId: this.raceId, seq: this.seq++, ks });
	}

	/** Signal completion: flush remaining keys, then send done. */
	done() {
		this.flush();
		this.send({ type: 'done', raceId: this.raceId });
	}

	/** Voluntarily abandon the active run. */
	abandon() {
		this.flush();
		this.send({ type: 'abandon', raceId: this.raceId });
	}

	close() {
		this.flush();
		this.ws?.close();
	}

	private send(obj: unknown) {
		if (this.ws?.readyState === WebSocket.OPEN) {
			this.ws.send(JSON.stringify(obj));
		}
	}
}
