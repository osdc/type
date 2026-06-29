<script lang="ts">
	import StatusBadge from '$lib/components/StatusBadge.svelte';

	let { data } = $props();
</script>

<div class="head">
	<h1>Your competitions</h1>
	<a class="btn primary" href="/organizer/new">New competition</a>
</div>

{#if data.competitions.length === 0}
	<p class="muted">No competitions yet. Create one to get started.</p>
{:else}
	<table>
		<thead>
			<tr>
				<th>Name</th>
				<th>Mode</th>
				<th>Status</th>
				<th>Visibility</th>
				<th>Join code</th>
				<th></th>
			</tr>
		</thead>
		<tbody>
			{#each data.competitions as c (c.id)}
				<tr>
					<td>{c.name}</td>
					<td>{c.mode}</td>
					<td><StatusBadge value={c.status} /></td>
					<td><StatusBadge value={c.visibility} /></td>
					<td><code>{c.joinCode}</code></td>
					<td><a href="/organizer/{c.id}">Manage →</a></td>
				</tr>
			{/each}
		</tbody>
	</table>
{/if}

<style>
	.head {
		display: flex;
		justify-content: space-between;
		align-items: center;
		margin-bottom: 1.5rem;
	}
	table {
		width: 100%;
		border-collapse: collapse;
	}
	th,
	td {
		text-align: left;
		padding: 0.6rem 0.5rem;
		border-bottom: 1px solid var(--border);
	}
	th {
		color: var(--muted);
		font-weight: 500;
	}
</style>
