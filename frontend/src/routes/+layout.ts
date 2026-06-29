import { api, ApiError } from '$lib/api';
import type { MeResponse, Player } from '$lib/types';
import type { LayoutLoad } from './$types';

// Load the current session for every page. Uses SvelteKit's fetch so cookies are
// forwarded during SSR.
export const load: LayoutLoad = async ({ fetch }) => {
	let player: Player | null = null;
	let organizersEnabled = true;
	let publicFeedEnabled = true;
	try {
		const me = await api.get<MeResponse>('/api/me', fetch);
		if (me.authenticated && me.player) player = me.player;
		organizersEnabled = me.organizersEnabled;
		publicFeedEnabled = me.publicFeedEnabled;
	} catch (e) {
		if (!(e instanceof ApiError)) throw e;
		// Unauthenticated or backend down -> treat as logged out.
	}
	// Whether the organizer console should be reachable for this user.
	const canOrganize = !!player?.isOrganizer && organizersEnabled;
	return { player, organizersEnabled, publicFeedEnabled, canOrganize };
};
