<script lang="ts">
	// Custom date+time picker (no native <input type="datetime-local">). Emits an ISO
	// 8601 UTC string via `value` (or '' when cleared), matching the toISO() contract
	// the create form already used.

	let {
		value = $bindable(''),
		placeholder = 'Pick a date & time',
		id
	}: {
		value?: string;
		placeholder?: string;
		id?: string;
	} = $props();

	let open = $state(false);
	let rootEl = $state<HTMLDivElement | null>(null);

	// Parse the incoming ISO value into a local Date (or null).
	const selected = $derived(value ? new Date(value) : null);

	// The month currently shown in the calendar.
	let view = $state(startOfMonth(value ? new Date(value) : new Date()));

	const WEEKDAYS = ['Su', 'Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa'];
	const MONTHS = [
		'January', 'February', 'March', 'April', 'May', 'June',
		'July', 'August', 'September', 'October', 'November', 'December'
	];

	function startOfMonth(d: Date): Date {
		return new Date(d.getFullYear(), d.getMonth(), 1);
	}

	const grid = $derived(buildGrid(view));
	function buildGrid(v: Date): Date[] {
		const first = startOfMonth(v);
		const start = new Date(first);
		start.setDate(1 - first.getDay()); // back up to the Sunday on/before the 1st
		return Array.from({ length: 42 }, (_, i) => {
			const d = new Date(start);
			d.setDate(start.getDate() + i);
			return d;
		});
	}

	const hour = $derived(selected ? selected.getHours() : 12);
	const minute = $derived(selected ? selected.getMinutes() : 0);

	function emit(d: Date) {
		value = d.toISOString();
	}

	function pickDay(day: Date) {
		const base = selected ?? new Date();
		const next = new Date(day.getFullYear(), day.getMonth(), day.getDate(), base.getHours(), base.getMinutes());
		emit(next);
	}

	function setHour(h: number) {
		const base = selected ?? new Date();
		const clamped = Math.max(0, Math.min(23, h));
		emit(new Date(base.getFullYear(), base.getMonth(), base.getDate(), clamped, base.getMinutes()));
	}
	function setMinute(m: number) {
		const base = selected ?? new Date();
		const clamped = Math.max(0, Math.min(59, m));
		emit(new Date(base.getFullYear(), base.getMonth(), base.getDate(), base.getHours(), clamped));
	}

	function clear() {
		value = '';
	}
	function selectNow() {
		const now = new Date();
		view = startOfMonth(now);
		emit(now);
	}

	function prevMonth() {
		view = new Date(view.getFullYear(), view.getMonth() - 1, 1);
	}
	function nextMonth() {
		view = new Date(view.getFullYear(), view.getMonth() + 1, 1);
	}

	function sameDay(a: Date | null, b: Date): boolean {
		return (
			!!a &&
			a.getFullYear() === b.getFullYear() &&
			a.getMonth() === b.getMonth() &&
			a.getDate() === b.getDate()
		);
	}
	const today = new Date();

	const display = $derived(
		selected
			? selected.toLocaleString(undefined, {
					year: 'numeric',
					month: 'short',
					day: 'numeric',
					hour: '2-digit',
					minute: '2-digit'
				})
			: ''
	);

	function pad(n: number): string {
		return n.toString().padStart(2, '0');
	}

	function onWindowClick(e: MouseEvent) {
		if (rootEl && !rootEl.contains(e.target as Node)) open = false;
	}
</script>

<svelte:window onclick={onWindowClick} />

<div class="dtp" bind:this={rootEl}>
	<button type="button" {id} class="trigger" aria-haspopup="dialog" aria-expanded={open} onclick={() => (open = !open)}>
		<span class:placeholder={!display}>{display || placeholder}</span>
		<span class="cal-icon">🗓</span>
	</button>

	{#if open}
		<div class="pop card" role="dialog" aria-label="Choose date and time">
			<div class="cal-head">
				<button type="button" class="nav" onclick={prevMonth} aria-label="Previous month">‹</button>
				<strong>{MONTHS[view.getMonth()]} {view.getFullYear()}</strong>
				<button type="button" class="nav" onclick={nextMonth} aria-label="Next month">›</button>
			</div>

			<div class="weekdays">
				{#each WEEKDAYS as wd (wd)}<span>{wd}</span>{/each}
			</div>
			<div class="days">
				{#each grid as day (day.toISOString())}
					<button
						type="button"
						class="day"
						class:muted-day={day.getMonth() !== view.getMonth()}
						class:selected={sameDay(selected, day)}
						class:today={sameDay(today, day)}
						onclick={() => pickDay(day)}
					>
						{day.getDate()}
					</button>
				{/each}
			</div>

			<div class="time-row">
				<span class="label">Time</span>
				<div class="time-inputs">
					<input
						type="number"
						min="0"
						max="23"
						aria-label="Hour"
						value={pad(hour)}
						onchange={(e) => setHour(parseInt(e.currentTarget.value || '0', 10))}
					/>
					<span class="colon">:</span>
					<input
						type="number"
						min="0"
						max="59"
						aria-label="Minute"
						value={pad(minute)}
						onchange={(e) => setMinute(parseInt(e.currentTarget.value || '0', 10))}
					/>
				</div>
			</div>

			<div class="dtp-actions">
				<button type="button" onclick={clear}>Clear</button>
				<button type="button" onclick={selectNow}>Now</button>
				<button type="button" class="primary" onclick={() => (open = false)}>Done</button>
			</div>
		</div>
	{/if}
</div>

<style>
	.dtp {
		position: relative;
		width: 100%;
	}
	.trigger {
		width: 100%;
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.5rem;
		background: var(--surface);
		text-align: left;
	}
	.trigger .placeholder {
		color: var(--muted);
	}
	.cal-icon {
		opacity: 0.7;
	}
	.pop {
		position: absolute;
		top: calc(100% + 4px);
		left: 0;
		z-index: 40;
		width: 280px;
		padding: 0.75rem;
	}
	.cal-head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		margin-bottom: 0.5rem;
	}
	.nav {
		padding: 0.1rem 0.55rem;
	}
	.weekdays,
	.days {
		display: grid;
		grid-template-columns: repeat(7, 1fr);
		gap: 2px;
	}
	.weekdays span {
		text-align: center;
		font-size: 0.7rem;
		color: var(--muted);
		padding: 0.25rem 0;
	}
	.day {
		padding: 0.35rem 0;
		border: 1px solid transparent;
		background: transparent;
		text-align: center;
		font-size: 0.85rem;
	}
	.day:hover {
		border-color: var(--border);
	}
	.day.muted-day {
		color: var(--muted);
		opacity: 0.5;
	}
	.day.today {
		border-color: var(--border);
	}
	.day.selected {
		background: var(--accent);
		color: var(--on-accent);
		border-color: var(--accent);
		font-weight: 600;
	}
	.time-row {
		display: flex;
		align-items: center;
		justify-content: space-between;
		margin-top: 0.75rem;
	}
	.time-row .label {
		font-size: 0.85rem;
		color: var(--muted);
	}
	.time-inputs {
		display: flex;
		align-items: center;
		gap: 0.25rem;
	}
	.time-inputs input {
		width: 3.2rem;
		text-align: center;
	}
	.colon {
		color: var(--muted);
	}
	.dtp-actions {
		display: flex;
		justify-content: flex-end;
		gap: 0.5rem;
		margin-top: 0.85rem;
	}
</style>
