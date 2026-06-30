// API helpers for organizer competition management.
import { api } from './api';
import type {
	Competition,
	CompetitionInput,
	CompetitionStatus,
	FeedCompetition,
	FingerprintReport,
	FlaggedResponse,
	MyCompetition,
	Visibility
} from './types';

type FetchLike = typeof fetch;
const seg = encodeURIComponent;

export const competitions = {
	list: (fetchFn?: FetchLike) =>
		api.get<{ competitions: Competition[] }>('/api/competitions', fetchFn).then((r) => r.competitions),

	get: (id: string, fetchFn?: FetchLike) =>
		api.get<Competition>(`/api/competitions/${seg(id)}`, fetchFn),

	create: (input: CompetitionInput) => api.post<Competition>('/api/competitions', input),

	update: (id: string, input: CompetitionInput) =>
		api.patch<Competition>(`/api/competitions/${seg(id)}`, input),

	remove: (id: string) => api.del<void>(`/api/competitions/${seg(id)}`),

	transition: (id: string, to: CompetitionStatus) =>
		api.post<Competition>(`/api/competitions/${seg(id)}/transition`, { to }),

	setVisibility: (id: string, visibility: Visibility) =>
		api.post<Competition>(`/api/competitions/${seg(id)}/visibility`, { visibility }),

	feed: (fetchFn?: FetchLike) =>
		api
			.get<{ competitions: FeedCompetition[] }>('/api/feed', fetchFn)
			.then((r) => r.competitions),

	mine: (fetchFn?: FetchLike) =>
		api
			.get<{ competitions: MyCompetition[] }>('/api/me/competitions', fetchFn)
			.then((r) => r.competitions),

	languages: (fetchFn?: FetchLike) =>
		api.get<{ languages: string[] }>('/api/languages', fetchFn).then((r) => r.languages),

	flagged: (id: string, fetchFn?: FetchLike) =>
		api.get<FlaggedResponse>(`/api/competitions/${seg(id)}/flagged`, fetchFn),

	fingerprint: (id: string, playerId: string, fetchFn?: FetchLike) =>
		api.get<FingerprintReport>(`/api/competitions/${seg(id)}/players/${seg(playerId)}/fingerprint`, fetchFn),

	reviewAttempt: (id: string, attemptId: string, action: 'accept' | 'reject') =>
		api.post<void>(`/api/competitions/${seg(id)}/attempts/${seg(attemptId)}/review`, { action })
};
