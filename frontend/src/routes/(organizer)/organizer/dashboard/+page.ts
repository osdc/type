import { admin } from '$lib/admin';
import type { PageLoad } from './$types';

export const load: PageLoad = async () => {
	// Fetch everything in parallel; each is best-effort (null/[] on failure).
	const [stats, allCompetitions, allUsers] = await Promise.all([
		admin.stats().catch(() => null),
		admin.competitions().catch(() => []),
		admin.users().catch(() => [])
	]);

	return { stats, allCompetitions, allUsers };
};
