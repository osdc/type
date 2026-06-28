import { redirect } from '@sveltejs/kit';
import { competitions } from '$lib/competitions';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, parent }) => {
	const { player } = await parent();
	if (!player) throw redirect(302, '/');
	const languages = await competitions.languages(fetch);
	return { languages };
};
