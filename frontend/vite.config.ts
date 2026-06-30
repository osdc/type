import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

// During development the Go backend runs on :8080. We proxy the API, OAuth and
// WebSocket paths through the Vite dev server so the browser talks to a single
// origin (localhost:5173) and session cookies stay same-origin.
const backend = process.env.BACKEND_URL ?? 'http://localhost:8080';

export default defineConfig({
	plugins: [
		sveltekit({
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},

			// The app is a single-origin SPA: no server-only code, and it talks to the
			// Go backend purely over relative-path client fetches, so we ship it as
			// static files (no Node runtime in production). `fallback` serves index.html
			// for unknown paths, letting SvelteKit's client router handle dynamic routes
			// like /c/[joinCode]. See https://svelte.dev/docs/kit/adapter-static
			adapter: adapter({ fallback: 'index.html' })
		})
	],
	server: {
		proxy: {
			'/api': { target: backend, changeOrigin: true },
			'/auth': { target: backend, changeOrigin: true },
			'/ws': { target: backend, changeOrigin: true, ws: true }
		}
	}
});
