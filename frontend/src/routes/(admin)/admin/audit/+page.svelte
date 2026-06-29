<script lang="ts">
	import { onMount, getContext } from 'svelte';
	import { ApiError } from '$lib/api';
	import { admin } from '$lib/admin';
	import type { AuditEntry } from '$lib/types';

	const onUnauthed = getContext<() => void>('admin-unauthed');

	let entries = $state<AuditEntry[]>([]);
	let loading = $state(true);
	let error = $state('');

	onMount(load);

	async function load() {
		try {
			entries = await admin.audit();
		} catch (e) {
			if (e instanceof ApiError && e.status === 401) onUnauthed();
			else error = 'Could not load the audit log.';
		} finally {
			loading = false;
		}
	}

	function when(iso: string): string {
		return new Date(iso).toLocaleString();
	}
</script>

<h1>Audit log</h1>
{#if error}<p class="err">{error}</p>{/if}

{#if loading}
	<p class="muted">Loading…</p>
{:else if entries.length === 0}
	<p class="muted">No admin actions recorded yet.</p>
{:else}
	<table>
		<thead>
			<tr><th>When</th><th>Action</th><th>Target</th><th>Detail</th></tr>
		</thead>
		<tbody>
			{#each entries as e (e.id)}
				<tr>
					<td class="muted nowrap">{when(e.createdAt)}</td>
					<td><code>{e.action}</code></td>
					<td class="muted">{e.targetType}{e.targetId ? ` · ${e.targetId}` : ''}</td>
					<td class="muted">{e.detail}</td>
				</tr>
			{/each}
		</tbody>
	</table>
{/if}

<style>
	h1 {
		margin: 0 0 1rem;
		font-size: 1.4rem;
	}
	table {
		width: 100%;
		border-collapse: collapse;
		font-size: 0.9rem;
	}
	th {
		text-align: left;
		color: var(--muted);
		font-weight: 600;
		padding: 0.5rem 0.6rem;
		border-bottom: 1px solid var(--border);
	}
	td {
		padding: 0.5rem 0.6rem;
		border-bottom: 1px solid var(--border);
		vertical-align: top;
	}
	code {
		color: var(--accent);
	}
	.nowrap {
		white-space: nowrap;
	}
	.err {
		color: var(--error);
	}
</style>
