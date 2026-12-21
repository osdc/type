<script lang="ts">
	import StatusBadge from '$lib/components/StatusBadge.svelte';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import { admin } from '$lib/admin';
	import type { AdminCompetition, AdminUser } from '$lib/types';

	let { data } = $props();

	const stats = $derived(data.stats);
	let allComps = $state((data.allCompetitions ?? []) as AdminCompetition[]);
	const comps = $derived(allComps);
	const users = $derived((data.allUsers ?? []) as AdminUser[]);

	// ── Competition status distribution ─────────────────────────────────
	const statusCounts = $derived(() => {
		const map: Record<string, number> = { draft: 0, open: 0, closed: 0, finalized: 0 };
		for (const c of comps) map[c.status] = (map[c.status] ?? 0) + 1;
		return map;
	});

	const statusColors: Record<string, string> = {
		draft: 'var(--muted)',
		open: 'var(--correct)',
		closed: 'var(--error)',
		finalized: 'var(--accent)'
	};

	// ── Top competitions by player count ─────────────────────────────────
	const topComps = $derived(
		[...comps].sort((a, b) => b.playerCount - a.playerCount).slice(0, 8)
	);
	const maxPlayers = $derived(Math.max(...topComps.map((c) => c.playerCount), 1));

	// ── Mode distribution ─────────────────────────────────────────────────
	const modeCounts = $derived(() => {
		const map: Record<string, number> = {};
		for (const c of comps) map[c.mode] = (map[c.mode] ?? 0) + 1;
		return map;
	});

	// ── User table sorting/filtering ──────────────────────────────────────
	let userSearch = $state('');
	let userFilter = $state<'all' | 'organizer' | 'banned'>('all');
	let selectedUser = $state<AdminUser | null>(null);

	const filteredUsers = $derived(
		users.filter((u) => {
			const q = userSearch.toLowerCase();
			const matchQ =
				!q ||
				u.displayName.toLowerCase().includes(q) ||
				u.username.toLowerCase().includes(q) ||
				u.login.toLowerCase().includes(q);
			const matchFilter =
				userFilter === 'all' ||
				(userFilter === 'organizer' && u.isOrganizer) ||
				(userFilter === 'banned' && u.banned);
			return matchQ && matchFilter;
		})
	);

	// Per-user competitions (competitions this user has played, from comps list)
	const userComps = $derived(
		selectedUser
			? comps.filter((c) => c.organizerId === selectedUser!.id)
			: []
	);

	// ── Stat card helper ──────────────────────────────────────────────────
	function pct(n: number, total: number) {
		if (!total) return '0%';
		return Math.round((n / total) * 100) + '%';
	}

	// ── Deletion logic ────────────────────────────────────────────────────
	let confirmOpen = $state(false);
	let toDelete = $state<AdminCompetition | null>(null);
	let busy = $state(false);
	let error = $state('');

	function askDelete(c: AdminCompetition) {
		toDelete = c;
		confirmOpen = true;
	}

	async function confirmDelete() {
		if (!toDelete) return;
		busy = true;
		error = '';
		try {
			await admin.deleteCompetition(toDelete.id);
			allComps = allComps.filter((x) => x.id !== toDelete!.id);
			confirmOpen = false;
		} catch {
			error = 'Could not delete.';
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Dashboard · Organizer · type</title></svelte:head>

<div class="dash">
	<h1 class="dash-title">Dashboard</h1>
	{#if error}<p class="err">{error}</p>{/if}

	<!-- ── Overview stat cards ─────────────────────────────────── -->
	{#if stats}
		<div class="stat-grid">
			<div class="stat-card">
				<span class="stat-num">{stats.players.total}</span>
				<span class="stat-lbl">Players</span>
				<div class="stat-sub">
					<span>{stats.players.organizers} organizers</span>
					<span class="sep">·</span>
					<span class="danger">{stats.players.banned} banned</span>
					<span class="sep">·</span>
					<span class="accent">+{stats.players.recentSignups} recent</span>
				</div>
			</div>
			<div class="stat-card">
				<span class="stat-num">{stats.competitions.total}</span>
				<span class="stat-lbl">Competitions</span>
				<div class="stat-sub">
					<span class="accent">{stats.competitions.open} open</span>
					<span class="sep">·</span>
					<span>{stats.competitions.draft} draft</span>
					<span class="sep">·</span>
					<span>{stats.competitions.finalized} finalized</span>
				</div>
			</div>
			<div class="stat-card">
				<span class="stat-num">{stats.attempts}</span>
				<span class="stat-lbl">Total attempts</span>
				<div class="stat-sub">
					<span>across all competitions</span>
				</div>
			</div>
		</div>
	{/if}

	<!-- ── Two-column charts row ───────────────────────────────── -->
	<div class="charts-row">

		<!-- Status distribution -->
		<div class="chart-card">
			<h2>Status distribution</h2>
			<div class="bar-list">
				{#each Object.entries(statusCounts()) as [status, count] (status)}
					<div class="bar-row">
						<span class="bar-label">{status}</span>
						<div class="bar-track">
							<div
								class="bar-fill"
								style="width:{pct(count, comps.length)}; background:{statusColors[status]}"
							></div>
						</div>
						<span class="bar-val">{count}</span>
					</div>
				{/each}
			</div>
			{#if comps.length === 0}
				<p class="empty-hint">No competitions yet.</p>
			{/if}
		</div>

		<!-- Mode distribution -->
		<div class="chart-card">
			<h2>Mode distribution</h2>
			<div class="donut-wrap">
				{#each Object.entries(modeCounts()) as [mode, count], i (mode)}
					<div class="donut-row">
						<span class="donut-dot" style="background: {i === 0 ? 'var(--accent)' : 'var(--correct)'}"></span>
						<span class="donut-lbl">{mode}</span>
						<span class="donut-val">{count} <span class="muted">({pct(count, comps.length)})</span></span>
					</div>
				{/each}
				{#if Object.keys(modeCounts()).length === 0}
					<p class="empty-hint">No data.</p>
				{/if}
			</div>
		</div>
	</div>

	<!-- ── Top competitions by players ────────────────────────── -->
	<div class="chart-card wide">
		<h2>Top competitions <span class="muted">by players enrolled</span></h2>
		{#if topComps.length === 0}
			<p class="empty-hint">No competitions.</p>
		{:else}
			<div class="bar-list">
				{#each topComps as c (c.id)}
					<div class="bar-row">
						<a class="bar-label comp-link" href="/organizer/{c.id}" title={c.name}>
							{c.name.length > 26 ? c.name.slice(0, 24) + '…' : c.name}
						</a>
						<div class="bar-track">
							<div
								class="bar-fill"
								style="width:{pct(c.playerCount, maxPlayers)}; background: var(--accent)"
							></div>
						</div>
						<span class="bar-val">{c.playerCount}</span>
						<StatusBadge value={c.status} />
					</div>
				{/each}
			</div>
		{/if}
	</div>

	<!-- ── All competitions table ──────────────────────────────── -->
	<div class="chart-card wide">
		<h2>All competitions</h2>
		{#if comps.length === 0}
			<p class="empty-hint">No competitions.</p>
		{:else}
			<table class="data-table">
				<thead>
					<tr>
						<th>Name</th>
						<th>Mode</th>
						<th>Status</th>
						<th>Players</th>
						<th>Organizer</th>
						<th></th>
					</tr>
				</thead>
				<tbody>
					{#each comps as c (c.id)}
						<tr>
							<td class="td-name">{c.name}</td>
							<td><span class="mode-badge">{c.mode}</span></td>
							<td><StatusBadge value={c.status} /></td>
							<td class="td-num">{c.playerCount}</td>
							<td class="muted">{c.organizerName}</td>
							<td>
								<div class="row-actions">
									<a href="/organizer/{c.id}">Manage</a>
									<a href="/c/{c.joinCode}" target="_blank" rel="noopener noreferrer">↗</a>
									<button class="icon-btn danger" onclick={() => askDelete(c)} aria-label="Delete">🗑</button>
								</div>
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{/if}
	</div>

	<!-- ── Users ───────────────────────────────────────────────── -->
	<div class="chart-card wide users-section">
		<div class="users-head">
			<h2>Users <span class="muted count">({filteredUsers.length})</span></h2>
			<div class="user-controls">
				<input
					type="search"
					placeholder="Search…"
					bind:value={userSearch}
					class="user-search"
				/>
				<div class="filter-tabs">
					{#each (['all', 'organizer', 'banned'] as const) as f (f)}
						<button
							class:active={userFilter === f}
							onclick={() => { userFilter = f; selectedUser = null; }}
						>{f}</button>
					{/each}
				</div>
			</div>
		</div>

		<div class="users-layout">
			<!-- User list -->
			<div class="user-list">
				{#each filteredUsers as u (u.id)}
					<button
						class="user-row"
						class:selected={selectedUser?.id === u.id}
						onclick={() => selectedUser = selectedUser?.id === u.id ? null : u}
					>
						<img src={u.avatarUrl} alt={u.displayName} class="avatar" width="32" height="32" />
						<div class="user-info">
							<span class="user-name">{u.displayName}</span>
							<span class="user-login muted">@{u.username}</span>
						</div>
						<div class="user-badges">
							{#if u.isOrganizer}<span class="pill org">org</span>{/if}
							{#if u.banned}<span class="pill ban">banned</span>{/if}
						</div>
					</button>
				{/each}
				{#if filteredUsers.length === 0}
					<p class="empty-hint">No users match.</p>
				{/if}
			</div>

			<!-- User detail panel -->
			{#if selectedUser}
				<div class="user-detail">
					<div class="detail-header">
						<img src={selectedUser.avatarUrl} alt="" class="avatar-lg" width="56" height="56" />
						<div>
							<p class="detail-name">{selectedUser.displayName}</p>
							<p class="muted detail-meta">@{selectedUser.username} · joined {new Date(selectedUser.createdAt).toLocaleDateString()}</p>
						</div>
					</div>

					<div class="detail-chips">
						{#if selectedUser.isOrganizer}<span class="pill org">Organizer</span>{/if}
						{#if selectedUser.banned}<span class="pill ban">Banned — {selectedUser.bannedReason || 'no reason given'}</span>{/if}
					</div>

					<h3>Competitions hosted</h3>
					{#if userComps.length === 0}
						<p class="muted" style="font-size:0.85rem">None.</p>
					{:else}
						<table class="mini-table">
							<thead><tr><th>Name</th><th>Status</th><th>Players</th></tr></thead>
							<tbody>
								{#each userComps as c (c.id)}
									<tr>
										<td><a href="/organizer/{c.id}">{c.name}</a></td>
										<td><StatusBadge value={c.status} /></td>
										<td>{c.playerCount}</td>
									</tr>
								{/each}
							</tbody>
						</table>
					{/if}
				</div>
			{:else}
				<div class="user-detail empty-detail">
					<p class="muted">Select a user to see details.</p>
				</div>
			{/if}
		</div>
	</div>
</div>

<ConfirmDialog
	bind:open={confirmOpen}
	title="Delete competition?"
	message={toDelete ? `Permanently delete “${toDelete.name}”? This cannot be undone.` : ''}
	confirmLabel="Delete"
	danger
	{busy}
	onconfirm={confirmDelete}
/>

<style>
	/* ── Layout ─────────────────────────────────────────────── */
	.dash {
		display: flex;
		flex-direction: column;
		gap: 1.25rem;
	}

	.dash-title {
		font-size: 1.5rem;
		font-weight: 700;
		margin: 0 0 0.25rem;
	}

	/* ── Stat cards ──────────────────────────────────────────── */
	.stat-grid {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
		gap: 1rem;
	}

	.stat-card {
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		padding: 1.25rem 1.5rem;
		display: flex;
		flex-direction: column;
		gap: 0.25rem;
	}

	.stat-num {
		font-size: 2.4rem;
		font-weight: 800;
		color: var(--accent);
		line-height: 1;
	}

	.stat-lbl {
		font-size: 0.8rem;
		text-transform: uppercase;
		letter-spacing: 0.06em;
		color: var(--muted);
	}

	.stat-sub {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem;
		font-size: 0.8rem;
		color: var(--muted);
		margin-top: 0.5rem;
	}

	.stat-sub .sep { color: var(--border); }
	.stat-sub .accent { color: var(--accent); }
	.stat-sub .danger { color: var(--error); }

	/* ── Chart cards ─────────────────────────────────────────── */
	.charts-row {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 1rem;
	}

	@media (max-width: 680px) {
		.charts-row { grid-template-columns: 1fr; }
	}

	.chart-card {
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		padding: 1.25rem 1.5rem;
	}

	.chart-card.wide {
		width: 100%;
	}

	.chart-card h2 {
		font-size: 0.95rem;
		font-weight: 600;
		margin: 0 0 1rem;
		color: var(--text);
	}

	/* ── Bar chart ───────────────────────────────────────────── */
	.bar-list {
		display: flex;
		flex-direction: column;
		gap: 0.6rem;
	}

	.bar-row {
		display: grid;
		grid-template-columns: 160px 1fr 2rem auto;
		align-items: center;
		gap: 0.65rem;
	}

	.bar-label {
		font-size: 0.82rem;
		color: var(--text);
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.comp-link {
		color: var(--accent);
		text-decoration: none;
	}
	.comp-link:hover { text-decoration: underline; }

	.bar-track {
		height: 8px;
		background: var(--surface-2);
		border-radius: 99px;
		overflow: hidden;
	}

	.bar-fill {
		height: 100%;
		border-radius: 99px;
		transition: width 0.4s ease;
	}

	.bar-val {
		font-size: 0.8rem;
		color: var(--muted);
		text-align: right;
		min-width: 1.5rem;
	}

	/* ── Donut-style list ────────────────────────────────────── */
	.donut-wrap {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
	}

	.donut-row {
		display: flex;
		align-items: center;
		gap: 0.65rem;
	}

	.donut-dot {
		width: 10px;
		height: 10px;
		border-radius: 50%;
		flex-shrink: 0;
	}

	.donut-lbl {
		font-size: 0.88rem;
		flex: 1;
	}

	.donut-val {
		font-size: 0.88rem;
		font-weight: 600;
	}

	/* ── Data tables ─────────────────────────────────────────── */
	.data-table,
	.mini-table {
		width: 100%;
		border-collapse: collapse;
		font-size: 0.88rem;
	}

	.data-table th,
	.data-table td,
	.mini-table th,
	.mini-table td {
		padding: 0.55rem 0.5rem;
		border-bottom: 1px solid var(--border);
		text-align: left;
	}

	.data-table th,
	.mini-table th {
		color: var(--muted);
		font-weight: 500;
		font-size: 0.78rem;
		text-transform: uppercase;
		letter-spacing: 0.05em;
	}

	.td-name {
		font-weight: 500;
		max-width: 220px;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.td-num {
		font-variant-numeric: tabular-nums;
	}

	.mode-badge {
		font-size: 0.75rem;
		color: var(--muted);
		background: var(--surface-2);
		padding: 0.1rem 0.45rem;
		border-radius: 99px;
		border: 1px solid var(--border);
	}

	.row-actions {
		display: flex;
		gap: 0.75rem;
		align-items: center;
		font-size: 0.82rem;
	}

	.icon-btn {
		background: transparent;
		border: none;
		padding: 0;
		cursor: pointer;
		font-size: 1.1rem;
		opacity: 0.6;
		transition: opacity 0.2s, color 0.2s;
	}
	.icon-btn:hover {
		opacity: 1;
	}
	.icon-btn.danger:hover {
		color: var(--error);
	}

	/* ── Users ───────────────────────────────────────────────── */
	.users-head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		flex-wrap: wrap;
		gap: 0.75rem;
		margin-bottom: 1rem;
	}

	.users-head h2 { margin: 0; }

	.count { font-weight: 400; }

	.user-controls {
		display: flex;
		gap: 0.5rem;
		align-items: center;
		flex-wrap: wrap;
	}

	.user-search {
		padding: 0.35rem 0.65rem;
		font-size: 0.85rem;
		background: var(--surface-2);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		color: var(--text);
		width: 180px;
	}

	.user-search:focus {
		outline: none;
		border-color: var(--accent);
	}

	.filter-tabs {
		display: flex;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		overflow: hidden;
	}

	.filter-tabs button {
		border: none;
		border-radius: 0;
		padding: 0.3rem 0.75rem;
		font-size: 0.8rem;
		background: transparent;
		color: var(--muted);
		cursor: pointer;
	}

	.filter-tabs button + button {
		border-left: 1px solid var(--border);
	}

	.filter-tabs button.active {
		background: var(--accent);
		color: var(--on-accent);
		font-weight: 600;
	}

	.users-layout {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 1rem;
		min-height: 280px;
	}

	@media (max-width: 720px) {
		.users-layout { grid-template-columns: 1fr; }
	}

	.user-list {
		display: flex;
		flex-direction: column;
		gap: 0.25rem;
		overflow-y: auto;
		max-height: 460px;
		padding-right: 0.25rem;
	}

	.user-row {
		display: flex;
		align-items: center;
		gap: 0.65rem;
		padding: 0.55rem 0.65rem;
		border-radius: var(--radius);
		background: transparent;
		border: 1px solid transparent;
		cursor: pointer;
		text-align: left;
		transition: background 0.12s, border-color 0.12s;
		width: 100%;
	}

	.user-row:hover {
		background: var(--surface-2);
	}

	.user-row.selected {
		background: var(--surface-2);
		border-color: var(--accent);
	}

	.avatar {
		border-radius: 50%;
		flex-shrink: 0;
	}

	.user-info {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
	}

	.user-name {
		font-size: 0.88rem;
		font-weight: 500;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.user-login {
		font-size: 0.78rem;
	}

	.user-badges {
		display: flex;
		gap: 0.3rem;
		flex-shrink: 0;
	}

	/* ── User detail panel ───────────────────────────────────── */
	.user-detail {
		border-left: 1px solid var(--border);
		padding-left: 1.25rem;
		display: flex;
		flex-direction: column;
		gap: 0.85rem;
	}

	.empty-detail {
		display: flex;
		align-items: center;
		justify-content: center;
	}

	.detail-header {
		display: flex;
		gap: 0.85rem;
		align-items: center;
	}

	.avatar-lg {
		border-radius: 50%;
	}

	.detail-name {
		font-weight: 700;
		font-size: 1.05rem;
		margin: 0;
	}

	.detail-meta {
		font-size: 0.8rem;
		margin: 0.1rem 0 0;
	}

	.detail-chips {
		display: flex;
		gap: 0.4rem;
		flex-wrap: wrap;
	}

	.user-detail h3 {
		font-size: 0.85rem;
		text-transform: uppercase;
		letter-spacing: 0.05em;
		color: var(--muted);
		margin: 0;
	}

	/* ── Pills ───────────────────────────────────────────────── */
	.pill {
		font-size: 0.7rem;
		padding: 0.1rem 0.45rem;
		border-radius: 99px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.03em;
	}

	.pill.org {
		background: rgba(226, 183, 20, 0.15);
		color: var(--accent);
		border: 1px solid rgba(226, 183, 20, 0.3);
	}

	.pill.ban {
		background: rgba(224, 108, 117, 0.15);
		color: var(--error);
		border: 1px solid rgba(224, 108, 117, 0.3);
	}

	.empty-hint {
		color: var(--muted);
		font-size: 0.85rem;
		margin: 0;
	}

	.muted { color: var(--muted); }
</style>
