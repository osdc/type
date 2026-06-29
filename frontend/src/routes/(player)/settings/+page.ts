import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
	const { player } = await parent();
	if (!player) throw redirect(302, '/');
	return { player };
};
