import { error } from '@sveltejs/kit';
import { api, ApiError } from '$lib/api';
import type { SharedPracticeRun } from '$lib/types';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, fetch }) => {
	try {
		return { run: await api.get<SharedPracticeRun>(`/api/practice/runs/${params.id}`, fetch) };
	} catch (e) {
		if (e instanceof ApiError && e.status === 404) throw error(404, 'Result not found');
		throw e;
	}
};
