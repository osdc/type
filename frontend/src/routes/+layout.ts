import { api, ApiError } from '$lib/api';
import type { MeResponse, Player } from '$lib/types';
import type { LayoutLoad } from './$types';

// Ship as a static single-page app: render entirely on the client (the session
// load below runs in the browser, where the session cookie is sent automatically)
// and skip prerendering, since every page depends on per-request data / auth.
export const ssr = false;
export const prerender = false;

// Load the current session for every page. Uses SvelteKit's fetch so cookies are
// forwarded during SSR.
export const load: LayoutLoad = async ({ fetch }) => {
	let player: Player | null = null;
	let hostingLocked = false;
	let publicFeedEnabled = true;
	let canHost = false;
	try {
		const me = await api.get<MeResponse>('/api/me', fetch);
		if (me.authenticated && me.player) player = me.player;
		hostingLocked = me.hostingLocked;
		publicFeedEnabled = me.publicFeedEnabled;
		canHost = me.canHost;
	} catch (e) {
		if (!(e instanceof ApiError)) throw e;
		// Unauthenticated or backend down -> treat as logged out.
	}
	// Hosting is open to everyone unless the admin locked it to organizers.
	return { player, hostingLocked, publicFeedEnabled, canHost };
};
