// API helpers for self-service profiles and public profile viewing.
import { api } from './api';
import type { Player, ProfileResponse } from './types';

type FetchLike = typeof fetch;

export const profile = {
	// Public profile by username.
	get: (username: string, fetchFn?: FetchLike) =>
		api.get<ProfileResponse>(`/api/users/${encodeURIComponent(username)}`, fetchFn),

	// Update the current user's display name and/or username.
	update: (body: { displayName?: string; username?: string }) =>
		api.patch<Player>('/api/me/profile', body),

	// Upload a new avatar image (png/jpeg/webp).
	uploadAvatar: (file: File) => {
		const form = new FormData();
		form.append('avatar', file);
		return api.postForm<Player>('/api/me/avatar', form);
	},

	// Revert to the GitHub avatar.
	resetAvatar: () => api.del<Player>('/api/me/avatar')
};
