<script lang="ts">
	// A small pill for competition status or visibility. Styling lives in app.css
	// (.badge + per-value modifier) so it's consistent everywhere.
	let { value, label }: { value: string; label?: string } = $props();
</script>

<span class="badge {value}">{label ?? value}</span>
