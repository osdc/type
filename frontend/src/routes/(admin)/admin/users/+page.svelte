<script lang="ts">
	import { onMount, getContext } from 'svelte';
	import { ApiError } from '$lib/api';
	import { admin } from '$lib/admin';
	import Avatar from '$lib/components/Avatar.svelte';
	import Modal from '$lib/components/Modal.svelte';
	import Select from '$lib/components/Select.svelte';
	import type { AdminUser } from '$lib/types';

	const onUnauthed = getContext<() => void>('admin-unauthed');

	let users = $state<AdminUser[]>([]);
	let q = $state('');
	let filter = $state('');
	let loading = $state(true);
	let error = $state('');
	let notice = $state('');

	// Manage modal state.
	let editing = $state<AdminUser | null>(null);
	let editOpen = $state(false);
	let draftName = $state('');
	let draftUsername = $state('');
	let banReason = $state('');
	let stats = $state<{ host: number; play: number } | null>(null);
	let busy = $state(false);
	let modalError = $state('');

	const filterOptions = [
		{ value: '', label: 'All users' },
		{ value: 'organizers', label: 'Organizers' },
		{ value: 'banned', label: 'Banned' }
	];

	onMount(load);

	let searchTimer: ReturnType<typeof setTimeout>;
	function onSearch() {
		clearTimeout(searchTimer);
		searchTimer = setTimeout(load, 250);
	}

	async function load() {
		loading = true;
		error = '';
		try {
			users = await admin.users({ q: q.trim() || undefined, filter: filter || undefined });
		} catch (e) {
			if (e instanceof ApiError && e.status === 401) onUnauthed();
			else error = 'Could not load users.';
		} finally {
			loading = false;
		}
	}

	function flash(msg: string) {
		notice = msg;
		setTimeout(() => (notice = ''), 2500);
	}

	async function openManage(u: AdminUser) {
		editing = u;
		draftName = u.displayName;
		draftUsername = u.username;
		banReason = u.bannedReason;
		stats = null;
		modalError = '';
		editOpen = true;
		try {
			const d = await admin.user(u.id);
			stats = { host: d.competitionsHost, play: d.competitionsPlay };
		} catch {
			// stats are non-critical
		}
	}

	function applyUpdated(u: AdminUser) {
		users = users.map((x) => (x.id === u.id ? u : x));
		editing = u;
	}

	async function patch(body: Record<string, unknown>) {
		if (!editing) return;
		busy = true;
		modalError = '';
		try {
			applyUpdated(await admin.patchUser(editing.id, body));
			flash('User updated.');
		} catch (e) {
			if (e instanceof ApiError && e.code === 'USERNAME_TAKEN') modalError = 'Username is taken.';
			else if (e instanceof ApiError && e.code === 'VALIDATION') modalError = e.message;
			else modalError = 'Update failed.';
		} finally {
			busy = false;
		}
	}

	async function resetSessions() {
		if (!editing) return;
		busy = true;
		try {
			await admin.resetSessions(editing.id);
			flash('Sessions revoked.');
		} catch {
			modalError = 'Could not reset sessions.';
		} finally {
			busy = false;
		}
	}
</script>

<div class="head">
	<h1>Users</h1>
	<div class="filters">
		<input class="search" placeholder="Search login, name, username…" bind:value={q} oninput={onSearch} />
		<div class="sel"><Select bind:value={filter} options={filterOptions} onchange={load} /></div>
	</div>
</div>

{#if notice}<p class="notice">{notice}</p>{/if}
{#if error}<p class="err">{error}</p>{/if}

{#if loading}
	<p class="muted">Loading…</p>
{:else}
	<div class="users">
		{#each users as u (u.id)}
			<div class="user-row" class:banned={u.banned}>
				<div class="who">
					<Avatar src={u.avatarUrl} name={u.displayName} size={36} />
					<div class="ident">
						<span class="name">{u.displayName}</span>
						<small class="muted">@{u.username} · {u.login}</small>
					</div>
				</div>
				<div class="tags">
					{#if u.isOrganizer}<span class="badge finalized">Organizer</span>{/if}
					{#if u.banned}<span class="badge closed">Banned</span>{/if}
				</div>
				<button onclick={() => openManage(u)}>Manage</button>
			</div>
		{:else}
			<p class="muted">No users found.</p>
		{/each}
	</div>
{/if}

<Modal bind:open={editOpen} title="Manage user">
	{#if editing}
		<div class="manage">
			<div class="manage-head">
				<Avatar src={editing.avatarUrl} name={editing.displayName} size={48} />
				<div>
					<a href="/u/{editing.username}" target="_blank" rel="noopener noreferrer">@{editing.username}</a>
					<small class="muted">
						{#if stats}{stats.host} hosted · {stats.play} played{:else}…{/if}
					</small>
				</div>
			</div>

			{#if modalError}<p class="err">{modalError}</p>{/if}

			<div class="field">
				<label class="label" for="dn">Display name</label>
				<input id="dn" bind:value={draftName} maxlength="120" />
			</div>
			<div class="field">
				<label class="label" for="un">Username</label>
				<input id="un" bind:value={draftUsername} />
			</div>
			<button
				onclick={() => patch({ displayName: draftName, username: draftUsername })}
				disabled={busy}
			>Save name & username</button>

			<hr />

			<div class="row">
				<button
					class:on={editing.isOrganizer}
					onclick={() => patch({ isOrganizer: !editing!.isOrganizer })}
					disabled={busy}
				>{editing.isOrganizer ? 'Revoke organizer' : 'Grant organizer'}</button>
				<button onclick={resetSessions} disabled={busy}>Reset sessions</button>
				<button onclick={() => patch({ resetAvatar: true })} disabled={busy}>Reset avatar</button>
			</div>

			<hr />

			<div class="field">
				<label class="label" for="br">Ban reason (optional)</label>
				<input id="br" bind:value={banReason} placeholder="reason shown in audit log" />
			</div>
			<button
				class="danger"
				class:on={editing.banned}
				onclick={() => patch({ banned: !editing!.banned, bannedReason: banReason })}
				disabled={busy}
			>{editing.banned ? 'Unban user' : 'Ban user'}</button>
		</div>
	{/if}
</Modal>

<style>
	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		margin-bottom: 1rem;
		flex-wrap: wrap;
	}
	.head h1 {
		margin: 0;
		font-size: 1.4rem;
	}
	.filters {
		display: flex;
		gap: 0.5rem;
		align-items: center;
	}
	.search {
		min-width: 240px;
	}
	.sel {
		width: 150px;
	}
	.users {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
	}
	.user-row {
		display: flex;
		align-items: center;
		gap: 1rem;
		padding: 0.6rem 0.85rem;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface);
	}
	.user-row.banned {
		opacity: 0.55;
	}
	.who {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		flex: 1;
		min-width: 0;
	}
	.ident {
		display: flex;
		flex-direction: column;
		gap: 0.1rem;
		min-width: 0;
	}
	.name {
		font-weight: 600;
	}
	.tags {
		display: flex;
		gap: 0.35rem;
	}
	.manage {
		display: flex;
		flex-direction: column;
		gap: 0.6rem;
	}
	.manage-head {
		display: flex;
		align-items: center;
		gap: 0.75rem;
	}
	.manage-head div {
		display: flex;
		flex-direction: column;
	}
	.row {
		display: flex;
		gap: 0.4rem;
		flex-wrap: wrap;
	}
	hr {
		border: none;
		border-top: 1px solid var(--border);
		margin: 0.4rem 0;
		width: 100%;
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
