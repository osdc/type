// Thin typed wrapper around fetch for the backend REST API. All requests are
// same-origin (the Vite dev server proxies /api and /auth to the Go backend) so
// session cookies are sent automatically.

export class ApiError extends Error {
	status: number;
	code: string;
	/** Field-level validation errors, when code === 'VALIDATION'. */
	fields?: Record<string, string>;
	constructor(status: number, code: string, message?: string, fields?: Record<string, string>) {
		super(message ?? code);
		this.status = status;
		this.code = code;
		this.fields = fields;
	}
}

type FetchLike = typeof fetch;

async function request<T>(
	method: string,
	path: string,
	body?: unknown,
	fetchFn: FetchLike = fetch
): Promise<T> {
	const res = await fetchFn(path, {
		method,
		credentials: 'include',
		headers: body !== undefined ? { 'Content-Type': 'application/json' } : undefined,
		body: body !== undefined ? JSON.stringify(body) : undefined
	});

	if (!res.ok) {
		let code = `HTTP_${res.status}`;
		let message: string | undefined;
		let fields: Record<string, string> | undefined;
		try {
			const data = await res.json();
			if (data?.error) code = data.error;
			if (data?.message) message = data.message;
			if (data?.fields) fields = data.fields;
		} catch {
			// non-JSON error body; keep defaults
		}
		throw new ApiError(res.status, code, message, fields);
	}

	if (res.status === 204) return undefined as T;
	return (await res.json()) as T;
}

// postForm sends multipart/form-data (e.g. file uploads). The browser sets the
// Content-Type boundary, so we must not set it ourselves.
async function postForm<T>(path: string, form: FormData): Promise<T> {
	const res = await fetch(path, { method: 'POST', credentials: 'include', body: form });
	if (!res.ok) {
		let code = `HTTP_${res.status}`;
		let message: string | undefined;
		try {
			const data = await res.json();
			if (data?.error) code = data.error;
			if (data?.message) message = data.message;
		} catch {
			// non-JSON error body; keep defaults
		}
		throw new ApiError(res.status, code, message);
	}
	if (res.status === 204) return undefined as T;
	return (await res.json()) as T;
}

export const api = {
	get: <T>(path: string, fetchFn?: FetchLike) => request<T>('GET', path, undefined, fetchFn),
	post: <T>(path: string, body?: unknown, fetchFn?: FetchLike) =>
		request<T>('POST', path, body, fetchFn),
	put: <T>(path: string, body?: unknown, fetchFn?: FetchLike) =>
		request<T>('PUT', path, body, fetchFn),
	patch: <T>(path: string, body?: unknown, fetchFn?: FetchLike) =>
		request<T>('PATCH', path, body, fetchFn),
	del: <T>(path: string, fetchFn?: FetchLike) => request<T>('DELETE', path, undefined, fetchFn),
	postForm
};
