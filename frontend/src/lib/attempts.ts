import { api } from './api';
import type { AttemptAnalytics } from './types';

const seg = encodeURIComponent;

export const attempts = {
	analytics: (joinCode: string, attemptId: string, fetchFn?: typeof fetch) =>
		api.get<AttemptAnalytics>(
			`/api/c/${seg(joinCode)}/attempts/${seg(attemptId)}/analytics`,
			fetchFn
		)
};
