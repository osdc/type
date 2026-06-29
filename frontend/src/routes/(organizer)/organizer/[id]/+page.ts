import { redirect } from '@sveltejs/kit';
import { competitions } from '$lib/competitions';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params, parent }) => {
	const { player } = await parent();
	if (!player) throw redirect(302, '/');
	const competition = await competitions.get(params.id, fetch);
	return { competition };
};
