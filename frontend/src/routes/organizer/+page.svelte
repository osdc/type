<script lang="ts">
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
				<th>Join code</th>
				<th></th>
			</tr>
		</thead>
		<tbody>
			{#each data.competitions as c (c.id)}
				<tr>
					<td>{c.name}</td>
					<td>{c.mode}</td>
					<td><span class="status status-{c.status}">{c.status}</span></td>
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
	.status {
		text-transform: capitalize;
		font-size: 0.85rem;
	}
	.status-open {
		color: var(--correct);
	}
	.status-draft {
		color: var(--muted);
	}
	.status-finalized {
		color: var(--accent);
	}
</style>
