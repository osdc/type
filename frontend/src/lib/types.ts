// Shared types mirroring the Go backend's JSON shapes.

export interface Player {
	id: string;
	login: string;
	username: string;
	displayName: string;
	avatarUrl: string;
	isOrganizer: boolean;
}

export interface MeResponse {
	authenticated: boolean;
	player?: Player;
	hostingLocked: boolean;
	canHost: boolean;
	publicFeedEnabled: boolean;
}

// PublicProfile is the viewable profile of any (non-banned) user.
export interface PublicProfile {
	username: string;
	displayName: string;
	avatarUrl: string;
	isOrganizer: boolean;
	createdAt: string;
}

export interface ProfileResponse {
	profile: PublicProfile;
	competitionsHosted: number;
	competitionsPlayed: number;
	stats: ProfileStats;
	recentAttempts: PublicAttempt[];
	competitions: FeedCompetition[];
	practice: { bests: PracticeRun[]; recent: PracticeRun[] };
}

export interface PracticeRun {
	id: string;
	lengthType: LengthType;
	lengthValue: number;
	wpm: number;
	accuracy: number;
	createdAt: string;
}

export interface SharedPracticeRun extends PracticeRun {
	verdict: 'accepted' | 'flagged' | 'rejected';
	player: { displayName: string; username: string; avatarUrl: string };
}

export interface ProfileStats {
	totalRuns: number;
	avgWpm: number;
	avgAccuracy: number;
	bestWpm: number;
}

export interface PublicAttempt {
	competitionName: string;
	joinCode: string;
	wpm: number;
	accuracy: number;
	score: number;
	committedAt: string;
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
	username: string;
	avatarUrl: string;
	score: number;
	accuracy: number;
	attempts: number;
}

export interface LeaderboardResponse {
	competition: Competition;
	entries: LeaderboardEntry[];
}

export interface AttemptKeystroke {
	k: string;
	t: number;
}

export interface AttemptArrival {
	seq: number;
	clientMaxT: number;
	serverElapsedMs: number;
	ok: boolean;
}

export interface AttemptAnalytics {
	attemptId: string;
	competitionId: string;
	mode: Mode;
	prompt: string;
	wpm: number;
	accuracy: number;
	score: number;
	verdict: string;
	reasons: string[];
	anticheatScore: number;
	startedAt: string;
	committedAt: string | null;
	auditAvailable: boolean;
	correctChars: number;
	incorrectChars: number;
	typedChars: number;
	durationMs: number;
	keystrokes: AttemptKeystroke[];
	arrivals: AttemptArrival[];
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

// --- Admin console ---

export interface AdminSettings {
	hosting_locked: boolean;
	public_feed_enabled: boolean;
	login_enabled: boolean;
}

export interface AdminUser {
	id: string;
	login: string;
	username: string;
	displayName: string;
	avatarUrl: string;
	isOrganizer: boolean;
	banned: boolean;
	bannedReason: string;
	createdAt: string;
}

export interface AdminUserDetail {
	user: AdminUser;
	competitionsHost: number;
	competitionsPlay: number;
}

export interface AdminStats {
	players: { total: number; banned: number; organizers: number; recentSignups: number };
	competitions: { total: number; draft: number; open: number; closed: number; finalized: number };
	attempts: number;
}

export interface AdminCompetition extends Competition {
	organizerName: string;
	playerCount: number;
}

export interface AuditEntry {
	id: string;
	action: string;
	targetType: string;
	targetId: string;
	detail: string;
	createdAt: string;
}
