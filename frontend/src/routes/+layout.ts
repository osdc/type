import { api, ApiError } from '$lib/api';
import type { MeResponse, Player } from '$lib/types';
import type { LayoutLoad } from './$types';

// Load the current session for every page. Uses SvelteKit's fetch so cookies are
// forwarded during SSR.
export const load: LayoutLoad = async ({ fetch }) => {
	let player: Player | null = null;
	try {
		const me = await api.get<MeResponse>('/api/me', fetch);
		if (me.authenticated && me.player) player = me.player;
	} catch (e) {
		if (!(e instanceof ApiError)) throw e;
		// Unauthenticated or backend down -> treat as logged out.
	}
	return { player };
};
