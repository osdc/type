// API helpers for the super-admin console. All requests rely on the dedicated
// admin session cookie issued by /api/admin/login.
import { api } from './api';
import type {
	AdminCompetition,
	AdminSettings,
	AdminStats,
	AdminUser,
	AdminUserDetail,
	AuditEntry,
	CompetitionStatus,
	Visibility
} from './types';

const seg = encodeURIComponent;

export const admin = {
	me: () => api.get<{ authenticated: boolean }>('/api/admin/me'),
	login: (username: string, password: string) =>
		api.post('/api/admin/login', { username, password }),
	logout: () => api.post('/api/admin/logout'),

	stats: () => api.get<AdminStats>('/api/admin/stats'),

	settings: () => api.get<{ settings: AdminSettings }>('/api/admin/settings').then((r) => r.settings),
	updateSettings: (patch: Partial<AdminSettings>) =>
		api.put<{ settings: AdminSettings }>('/api/admin/settings', patch).then((r) => r.settings),

	users: (params: { q?: string; filter?: string } = {}) => {
		const sp = new URLSearchParams();
		if (params.q) sp.set('q', params.q);
		if (params.filter) sp.set('filter', params.filter);
		const qs = sp.toString();
		return api.get<{ users: AdminUser[] }>(`/api/admin/users${qs ? `?${qs}` : ''}`).then((r) => r.users);
	},
	user: (id: string) => api.get<AdminUserDetail>(`/api/admin/users/${seg(id)}`),
	patchUser: (id: string, body: Record<string, unknown>) =>
		api.patch<AdminUser>(`/api/admin/users/${seg(id)}`, body),
	resetSessions: (id: string) => api.post(`/api/admin/users/${seg(id)}/reset-sessions`),

	competitions: (params: { status?: string; q?: string } = {}) => {
		const sp = new URLSearchParams();
		if (params.status) sp.set('status', params.status);
		if (params.q) sp.set('q', params.q);
		const qs = sp.toString();
		return api
			.get<{ competitions: AdminCompetition[] }>(`/api/admin/competitions${qs ? `?${qs}` : ''}`)
			.then((r) => r.competitions);
	},
	transition: (id: string, to: CompetitionStatus) =>
		api.post<AdminCompetition>(`/api/admin/competitions/${seg(id)}/transition`, { to }),
	setVisibility: (id: string, visibility: Visibility) =>
		api.post<AdminCompetition>(`/api/admin/competitions/${seg(id)}/visibility`, { visibility }),
	deleteCompetition: (id: string) => api.del<void>(`/api/admin/competitions/${seg(id)}`),

	audit: () => api.get<{ entries: AuditEntry[] }>('/api/admin/audit').then((r) => r.entries)
};
