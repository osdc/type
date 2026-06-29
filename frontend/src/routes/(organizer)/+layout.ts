import { redirect } from '@sveltejs/kit';
import type { LayoutLoad } from './$types';

// Gate the hosting console: you must be signed in and allowed to host. Hosting is
// open to everyone by default, but when the admin locks it, only admin-granted
// organizers may reach the console. Otherwise bounce to the player app.
export const load: LayoutLoad = async ({ parent }) => {
	const { player, canHost } = await parent();
	if (!player) throw redirect(302, '/');
	if (!canHost) throw redirect(302, '/');
	return {};
};
