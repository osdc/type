<script lang="ts">
	import { onMount } from 'svelte';
	import { api, ApiError } from '$lib/api';

	interface AdminUser {
		id: string;
		login: string;
		displayName: string;
		avatarUrl: string;
		isOrganizer: boolean;
		banned: boolean;
		createdAt: string;
	}

	interface Settings {
		organizers_enabled: boolean;
		public_feed_enabled: boolean;
		login_enabled: boolean;
	}

	let checking = $state(true);
	let authed = $state(false);

	let username = $state('');
	let password = $state('');
	let loginError = $state('');

	let settings = $state<Settings | null>(null);
	let users = $state<AdminUser[]>([]);
	let nameDrafts = $state<Record<string, string>>({});
	let notice = $state('');
	let errorMsg = $state('');

	onMount(async () => {
		try {
			const me = await api.get<{ authenticated: boolean }>('/api/admin/me');
			authed = me.authenticated;
			if (authed) await loadAll();
		} catch {
			authed = false;
		} finally {
			checking = false;
		}
	});

	async function loadAll() {
		const [s, u] = await Promise.all([
			api.get<{ settings: Settings }>('/api/admin/settings'),
			api.get<{ users: AdminUser[] }>('/api/admin/users')
		]);
		settings = s.settings;
		users = u.users;
		nameDrafts = Object.fromEntries(u.users.map((x) => [x.id, x.displayName]));
	}

	async function login(e: Event) {
		e.preventDefault();
		loginError = '';
		try {
			await api.post('/api/admin/login', { username, password });
			authed = true;
			password = '';
			await loadAll();
		} catch (err) {
			loginError = err instanceof ApiError ? err.message : 'Login failed.';
		}
	}

	async function logout() {
		await api.post('/api/admin/logout');
		authed = false;
		settings = null;
		users = [];
	}

	function flash(msg: string) {
		notice = msg;
		setTimeout(() => (notice = ''), 2500);
	}

	async function updateSetting(key: keyof Settings, value: boolean) {
		if (!settings) return;
		const prev = settings[key];
		settings = { ...settings, [key]: value };
		try {
			const res = await api.put<{ settings: Settings }>('/api/admin/settings', { [key]: value });
			settings = res.settings;
			flash('Settings saved.');
		} catch {
			settings = { ...settings, [key]: prev };
			errorMsg = 'Could not save settings.';
		}
	}

	async function patchUser(id: string, body: Record<string, unknown>) {
		errorMsg = '';
		try {
			const updated = await api.patch<AdminUser>(`/api/admin/users/${id}`, body);
			users = users.map((u) => (u.id === id ? updated : u));
			nameDrafts[id] = updated.displayName;
			flash('User updated.');
		} catch (err) {
			errorMsg = err instanceof ApiError ? err.message : 'Update failed.';
		}
	}

	async function resetSessions(id: string) {
		errorMsg = '';
		try {
			await api.post(`/api/admin/users/${id}/reset-sessions`);
			flash('Sessions revoked.');
		} catch {
			errorMsg = 'Could not reset sessions.';
		}
	}
</script>

<svelte:head><title>Admin · type</title></svelte:head>

<header class="bar">
	<div class="left">
		<span class="brand">⌨ type</span>
		<span class="tag">Super Admin</span>
	</div>
	<nav class="right">
		<a class="btn" href="/">← Player app</a>
		{#if authed}<button onclick={logout}>Log out</button>{/if}
	</nav>
</header>

<main class="wrap">
	{#if checking}
		<p class="muted">Loading…</p>
	{:else if !authed}
		<div class="card login">
			<h1>Admin sign in</h1>
			{#if loginError}<p class="err">{loginError}</p>{/if}
			<form onsubmit={login}>
				<label>
					Username
					<input bind:value={username} autocomplete="username" />
				</label>
				<label>
					Password
					<input type="password" bind:value={password} autocomplete="current-password" />
				</label>
				<button class="primary" type="submit">Sign in</button>
			</form>
		</div>
	{:else}
		{#if notice}<p class="notice">{notice}</p>{/if}
		{#if errorMsg}<p class="err">{errorMsg}</p>{/if}

		<section>
			<h2>Server settings</h2>
			{#if settings}
				<div class="settings">
					<label class="toggle">
						<input
							type="checkbox"
							checked={settings.organizers_enabled}
							onchange={(e) => updateSetting('organizers_enabled', e.currentTarget.checked)}
						/>
						<span>
							<strong>Organizers enabled</strong>
							<small class="muted">When off, no one can access the organizer console.</small>
						</span>
					</label>
					<label class="toggle">
						<input
							type="checkbox"
							checked={settings.public_feed_enabled}
							onchange={(e) => updateSetting('public_feed_enabled', e.currentTarget.checked)}
						/>
						<span>
							<strong>Public feed</strong>
							<small class="muted">Show the public competition discovery feed to players.</small>
						</span>
					</label>
					<label class="toggle">
						<input
							type="checkbox"
							checked={settings.login_enabled}
							onchange={(e) => updateSetting('login_enabled', e.currentTarget.checked)}
						/>
						<span>
							<strong>Logins enabled</strong>
							<small class="muted">When off, new sign-ins are blocked; existing sessions keep working.</small>
						</span>
					</label>
				</div>
			{/if}
		</section>

		<section>
			<h2>Users <span class="muted">({users.length})</span></h2>
			<div class="users">
				{#each users as u (u.id)}
					<div class="user-row" class:banned={u.banned}>
						<div class="who">
							{#if u.avatarUrl}<img src={u.avatarUrl} alt="" width="32" height="32" />{/if}
							<div class="ident">
								<input
									class="name"
									bind:value={nameDrafts[u.id]}
									onkeydown={(e) => e.key === 'Enter' && patchUser(u.id, { displayName: nameDrafts[u.id] })}
								/>
								<small class="muted">@{u.login}</small>
							</div>
						</div>
						<div class="actions">
							{#if nameDrafts[u.id] !== u.displayName}
								<button onclick={() => patchUser(u.id, { displayName: nameDrafts[u.id] })}>Save name</button>
							{/if}
							<button
								class:on={u.isOrganizer}
								onclick={() => patchUser(u.id, { isOrganizer: !u.isOrganizer })}
							>
								{u.isOrganizer ? 'Organizer ✓' : 'Make organizer'}
							</button>
							<button onclick={() => resetSessions(u.id)}>Reset sessions</button>
							<button
								class="danger"
								class:on={u.banned}
								onclick={() => patchUser(u.id, { banned: !u.banned })}
							>
								{u.banned ? 'Unban' : 'Ban'}
							</button>
						</div>
					</div>
				{:else}
					<p class="muted">No users yet.</p>
				{/each}
			</div>
		</section>
	{/if}
</main>

<style>
	.bar {
		display: flex;
		align-items: center;
		justify-content: space-between;
		padding: 0.75rem 1.25rem;
		border-bottom: 1px solid var(--border);
		background: var(--surface);
	}
	.bar .left {
		display: flex;
		align-items: center;
		gap: 0.85rem;
	}
	.brand {
		font-weight: 700;
		font-size: 1.1rem;
	}
	.tag {
		font-size: 0.75rem;
		text-transform: uppercase;
		letter-spacing: 1px;
		color: #111;
		background: var(--error);
		padding: 0.15rem 0.5rem;
		border-radius: 999px;
		font-weight: 600;
	}
	.bar .right {
		display: flex;
		gap: 1rem;
		align-items: center;
	}
	.wrap {
		max-width: 880px;
		margin: 0 auto;
		padding: 2rem 1.25rem;
	}
	section {
		margin-bottom: 2.5rem;
	}
	.login {
		max-width: 360px;
		margin: 3rem auto;
	}
	.login form {
		display: flex;
		flex-direction: column;
		gap: 1rem;
		margin-top: 1rem;
	}
	label {
		display: flex;
		flex-direction: column;
		gap: 0.35rem;
	}
	input {
		padding: 0.5rem 0.6rem;
		background: var(--surface-2);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		color: var(--text);
	}
	.settings {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
	}
	.toggle {
		flex-direction: row;
		align-items: flex-start;
		gap: 0.75rem;
		padding: 0.85rem 1rem;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface);
		cursor: pointer;
	}
	.toggle input {
		margin-top: 0.2rem;
		width: auto;
	}
	.toggle span {
		display: flex;
		flex-direction: column;
	}
	.toggle small {
		display: block;
	}
	.users {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
	}
	.user-row {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.6rem 0.85rem;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface);
		flex-wrap: wrap;
	}
	.user-row.banned {
		opacity: 0.55;
	}
	.who {
		display: flex;
		align-items: center;
		gap: 0.6rem;
	}
	.who img {
		border-radius: 50%;
	}
	.ident {
		display: flex;
		flex-direction: column;
		gap: 0.15rem;
	}
	input.name {
		padding: 0.25rem 0.4rem;
		font-weight: 600;
	}
	.actions {
		display: flex;
		gap: 0.4rem;
		flex-wrap: wrap;
	}
	.actions button {
		font-size: 0.85rem;
		padding: 0.35rem 0.6rem;
	}
	button.on {
		border-color: var(--accent);
		color: var(--accent);
	}
	button.danger.on {
		border-color: var(--error);
		color: var(--error);
	}
	.notice {
		color: var(--correct);
	}
	.err {
		color: var(--error);
	}
</style>
