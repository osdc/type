// Shared types mirroring the Go backend's JSON shapes.

export interface Player {
	id: string;
	login: string;
	displayName: string;
	avatarUrl: string;
	isOrganizer: boolean;
}

export interface MeResponse {
	authenticated: boolean;
	player?: Player;
	organizersEnabled: boolean;
	publicFeedEnabled: boolean;
}

export type Mode = 'heat' | 'individual';
export type Scoring = 'best_of_n' | 'average_of_n';
export type LengthType = 'words' | 'time';
export type TimingType = 'scheduled' | 'window';
export type CompetitionStatus = 'draft' | 'open' | 'closed' | 'finalized';
export type Visibility = 'public' | 'unlisted';

export interface PromptLength {
	type: LengthType;
	value: number;
}

export interface PromptConfig {
	language: string;
	length: PromptLength;
}

export interface Timing {
	type: TimingType;
	startsAt?: string | null;
	durationMs?: number | null;
	opensAt?: string | null;
	closesAt?: string | null;
}

export interface Competition {
	id: string;
	organizerId: string;
	name: string;
	mode: Mode;
	attempts: number;
	scoring: Scoring;
	minAttemptsToQualify: number;
	promptConfig: PromptConfig;
	accuracyFloor: number;
	abandonRefundCap: number;
	timing: Timing;
	joinCode: string;
	status: CompetitionStatus;
	visibility: Visibility;
	createdAt: string;
}

export interface CompetitionInput {
	name: string;
	mode: Mode;
	attempts?: number;
	scoring: Scoring;
	minAttemptsToQualify?: number;
	promptConfig: PromptConfig;
	accuracyFloor?: number;
	abandonRefundCap?: number;
	timing: Timing;
	visibility?: Visibility;
}

// MyCompetition is an entry in the player's joined-competitions list.
export interface MyCompetition {
	competition: Competition;
	creditsLeft: number;
}

// FeedCompetition is a public-feed entry (subset of Competition + discovery metadata).
export interface FeedCompetition {
	id: string;
	name: string;
	mode: Mode;
	scoring: Scoring;
	status: CompetitionStatus;
	joinCode: string;
	organizerName: string;
	playerCount: number;
	createdAt: string;
}

export interface ValidationFields {
	error: 'VALIDATION';
	fields: Record<string, string>;
}

export interface EnrollmentView {
	creditsTotal: number;
	creditsUsed: number;
	creditsReserved: number;
	creditsLeft: number;
	abandons: number;
	aggScore: number;
	aggAccuracy: number;
	qualified: boolean;
}

export interface CompetitionByCode {
	competition: Competition;
	enrollment?: EnrollmentView;
}

export interface LeaderboardEntry {
	rank: number;
	playerId: string;
	name: string;
	avatarUrl: string;
	score: number;
	accuracy: number;
	attempts: number;
}

export interface LeaderboardResponse {
	competition: Competition;
	entries: LeaderboardEntry[];
}

export interface FlaggedAttempt {
	attemptId: string;
	playerId: string;
	name: string;
	wpm: number;
	accuracy: number;
	score: number;
	anticheatScore: number;
	committedAt: string;
	inTopN: boolean;
}

export interface AbandonAbuse {
	id: string;
	player_id: string;
	display_name: string;
	abandons: number;
	abandon_refund_cap: number;
}

export interface FlaggedResponse {
	flagged: FlaggedAttempt[];
	abandonAbuse: AbandonAbuse[];
}

export interface FingerprintEntry {
	attemptId: string;
	mean: number;
	cv: number;
}

export interface FingerprintReport {
	entries: FingerprintEntry[];
	maxSimilarity: number;
	suspicious: boolean;
}
