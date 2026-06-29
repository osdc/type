import { redirect } from '@sveltejs/kit';
import type { LayoutLoad } from './$types';

// Gate the entire organizer console: you must be signed in, hold the organizer
// role, and the global organizer toggle must be on. Otherwise bounce to the
// player app (the console must be invisible to non-organizers).
export const load: LayoutLoad = async ({ parent }) => {
	const { player, canOrganize } = await parent();
	if (!player) throw redirect(302, '/');
	if (!canOrganize) throw redirect(302, '/');
	return {};
};
