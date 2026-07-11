import { redirect } from '@sveltejs/kit';
import { attempts } from '$lib/attempts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params, parent }) => {
	const { player } = await parent();
	if (!player) throw redirect(302, '/');
	const analytics = await attempts.analytics(params.joinCode, params.attemptId, fetch);
	return { code: params.joinCode, analytics };
};
