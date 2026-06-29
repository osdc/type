import { redirect } from '@sveltejs/kit';
import { competitions } from '$lib/competitions';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params, parent }) => {
	const { player } = await parent();
	if (!player) throw redirect(302, '/');
	const [competition, flagged] = await Promise.all([
		competitions.get(params.id, fetch),
		competitions.flagged(params.id, fetch)
	]);
	return { id: params.id, competition, ...flagged };
};
