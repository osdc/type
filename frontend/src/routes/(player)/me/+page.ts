import { redirect } from '@sveltejs/kit';
import { competitions } from '$lib/competitions';
import type { MyCompetition } from '$lib/types';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, parent }) => {
	const { player } = await parent();
	if (!player) throw redirect(302, '/');
	let mine: MyCompetition[] = [];
	try {
		mine = await competitions.mine(fetch);
	} catch {
		// Best-effort; show an empty list on failure.
	}
	return { mine };
};
