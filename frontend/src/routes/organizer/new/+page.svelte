<script lang="ts">
	import { goto } from '$app/navigation';
	import { competitions } from '$lib/competitions';
	import { ApiError } from '$lib/api';
	import type { CompetitionInput, LengthType, Mode, Scoring, TimingType } from '$lib/types';

	let { data } = $props();

	// Form state with sensible defaults matching the backend.
	let name = $state('');
	let mode = $state<Mode>('individual');
	let attempts = $state(3);
	let scoring = $state<Scoring>('best_of_n');
	const defaultLanguage = data.languages[0] ?? 'english-1k';
	let language = $state(defaultLanguage);
	let lengthType = $state<LengthType>('words');
	let lengthValue = $state(50);
	let accuracyFloor = $state(0.9);
	let abandonRefundCap = $state(2);
	let timingType = $state<TimingType>('window');
	// datetime-local strings
	let opensAt = $state('');
	let closesAt = $state('');
	let startsAt = $state('');
	let durationMin = $state(10);

	let fieldErrors = $state<Record<string, string>>({});
	let formError = $state('');
	let submitting = $state(false);

	function toISO(local: string): string | null {
		return local ? new Date(local).toISOString() : null;
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		fieldErrors = {};
		formError = '';
		submitting = true;

		const input: CompetitionInput = {
			name,
			mode,
			attempts,
			scoring,
			promptConfig: { language, length: { type: lengthType, value: lengthValue } },
			accuracyFloor,
			abandonRefundCap,
			timing:
				timingType === 'window'
					? { type: 'window', opensAt: toISO(opensAt), closesAt: toISO(closesAt) }
					: { type: 'scheduled', startsAt: toISO(startsAt), durationMs: durationMin * 60_000 }
		};

		try {
			const created = await competitions.create(input);
			await goto(`/organizer/${created.id}`);
		} catch (err) {
			if (err instanceof ApiError && err.code === 'VALIDATION') {
				fieldErrors = err.fields ?? {};
				formError = 'Please fix the highlighted fields.';
			} else if (err instanceof ApiError) {
				formError = err.message || err.code;
			} else {
				formError = 'Unexpected error';
			}
		} finally {
			submitting = false;
		}
	}
</script>

<h1>New competition</h1>

{#if formError}
	<p class="form-error">{formError}</p>
{/if}

<form onsubmit={submit} class="card">
	<label>
		Name
		<input bind:value={name} required />
		{#if fieldErrors['name']}<small class="err">{fieldErrors['name']}</small>{/if}
	</label>

	<div class="row">
		<label>
			Mode
			<select bind:value={mode}>
				<option value="individual">Individual (solo async)</option>
				<option value="heat">Heat (live lobbies)</option>
			</select>
		</label>
		<label>
			Scoring
			<select bind:value={scoring}>
				<option value="best_of_n">Best of N</option>
				<option value="average_of_n">Average of N</option>
			</select>
		</label>
		<label>
			Attempts (N)
			<input type="number" min="1" max="50" bind:value={attempts} />
			{#if fieldErrors['attempts']}<small class="err">{fieldErrors['attempts']}</small>{/if}
		</label>
	</div>

	<div class="row">
		<label>
			Language
			<select bind:value={language}>
				{#each data.languages as l (l)}
					<option value={l}>{l}</option>
				{/each}
			</select>
		</label>
		<label>
			Length type
			<select bind:value={lengthType}>
				<option value="words">Words (fixed count)</option>
				<option value="time">Time (seconds)</option>
			</select>
		</label>
		<label>
			{lengthType === 'words' ? 'Word count' : 'Seconds'}
			<input type="number" min="1" bind:value={lengthValue} />
			{#if fieldErrors['promptConfig.length.value']}
				<small class="err">{fieldErrors['promptConfig.length.value']}</small>
			{/if}
		</label>
	</div>

	<div class="row">
		<label>
			Accuracy floor (0–1)
			<input type="number" min="0" max="1" step="0.01" bind:value={accuracyFloor} />
		</label>
		<label>
			Abandon refund cap
			<input type="number" min="0" bind:value={abandonRefundCap} />
		</label>
	</div>

	<fieldset>
		<legend>Timing</legend>
		<label class="inline">
			<input type="radio" bind:group={timingType} value="window" /> Window (play anytime)
		</label>
		<label class="inline">
			<input type="radio" bind:group={timingType} value="scheduled" /> Scheduled (timed event)
		</label>

		{#if timingType === 'window'}
			<div class="row">
				<label>
					Opens at
					<input type="datetime-local" bind:value={opensAt} />
					{#if fieldErrors['timing.opensAt']}<small class="err">{fieldErrors['timing.opensAt']}</small>{/if}
				</label>
				<label>
					Closes at
					<input type="datetime-local" bind:value={closesAt} />
					{#if fieldErrors['timing.closesAt']}<small class="err">{fieldErrors['timing.closesAt']}</small>{/if}
				</label>
			</div>
		{:else}
			<div class="row">
				<label>
					Starts at
					<input type="datetime-local" bind:value={startsAt} />
					{#if fieldErrors['timing.startsAt']}<small class="err">{fieldErrors['timing.startsAt']}</small>{/if}
				</label>
				<label>
					Duration (minutes)
					<input type="number" min="1" bind:value={durationMin} />
					{#if fieldErrors['timing.durationMs']}<small class="err">{fieldErrors['timing.durationMs']}</small>{/if}
				</label>
			</div>
		{/if}
	</fieldset>

	<div class="actions">
		<a class="btn" href="/organizer">Cancel</a>
		<button class="primary" type="submit" disabled={submitting}>
			{submitting ? 'Creating…' : 'Create competition'}
		</button>
	</div>
</form>

<style>
	form label {
		display: block;
		margin-bottom: 1rem;
		color: var(--muted);
	}
	form input,
	form select {
		display: block;
		width: 100%;
		margin-top: 0.3rem;
		color: var(--text);
	}
	.row {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 1rem;
	}
	.inline {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		margin-right: 1.5rem;
	}
	.inline input {
		display: inline;
		width: auto;
		margin: 0;
	}
	fieldset {
		border: 1px solid var(--border);
		border-radius: var(--radius);
		margin: 1rem 0;
	}
	legend {
		color: var(--muted);
	}
	.actions {
		display: flex;
		justify-content: flex-end;
		gap: 0.75rem;
		margin-top: 1rem;
	}
	.err {
		color: var(--error);
	}
	.form-error {
		color: var(--error);
	}
</style>
