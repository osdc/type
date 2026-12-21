import { competitions } from '$lib/competitions';
import type { FeedCompetition } from '$lib/types';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch }) => {
	let feed: FeedCompetition[] = [];
	try {
		feed = await competitions.feed(fetch);
	} catch {
		// Feed is best-effort; an empty list is a fine fallback.
	}
	return { feed };
};
