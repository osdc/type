import { redirect } from '@sveltejs/kit';
import { api } from '$lib/api';
import type { LeaderboardResponse } from '$lib/types';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params, parent }) => {
	const { player } = await parent();
	if (!player) throw redirect(302, '/');
	const data = await api.get<LeaderboardResponse>(
		`/api/c/${encodeURIComponent(params.joinCode)}/leaderboard`,
		fetch
	);
	return { code: params.joinCode, ...data };
};
