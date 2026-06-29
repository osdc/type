import { error } from '@sveltejs/kit';
import { ApiError } from '$lib/api';
import { profile } from '$lib/profile';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, fetch }) => {
	try {
		return await profile.get(params.username, fetch);
	} catch (e) {
		if (e instanceof ApiError && e.status === 404) throw error(404, 'User not found');
		throw e;
	}
};
