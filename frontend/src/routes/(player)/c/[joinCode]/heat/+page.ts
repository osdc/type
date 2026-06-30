import { redirect } from '@sveltejs/kit';
import { api } from '$lib/api';
import type { CompetitionByCode } from '$lib/types';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params, parent }) => {
	const { player } = await parent();
	if (!player) throw redirect(302, '/');
	const data = await api.get<CompetitionByCode>(`/api/c/${encodeURIComponent(params.joinCode)}`, fetch);
	return { code: params.joinCode, ...data };
};
