<script lang="ts">
	import { goto } from '$app/navigation';
	import { competitions } from '$lib/competitions';
	import { ApiError } from '$lib/api';
	import Select from '$lib/components/Select.svelte';
	import DateTimePicker from '$lib/components/DateTimePicker.svelte';
	import type {
		CompetitionInput,
		LengthType,
		Mode,
		Scoring,
		TimingType,
		Visibility
	} from '$lib/types';

	let { data } = $props();

	// Form state with sensible defaults matching the backend.
	let name = $state('');
	let mode = $state<Mode>('individual');
	let attempts = $state(3);
	let scoring = $state<Scoring>('best_of_n');
	let language = $state('english-1k');
	let lengthType = $state<LengthType>('words');
	let lengthValue = $state(50);
	let accuracyFloor = $state(0.9);
	let abandonRefundCap = $state(2);
	let timingType = $state<TimingType>('window');
	let visibility = $state<Visibility>('unlisted');
	// ISO 8601 strings (emitted by DateTimePicker)
	let opensAt = $state('');
	let closesAt = $state('');
	let startsAt = $state('');
	let durationMin = $state(10);

	let fieldErrors = $state<Record<string, string>>({});
	let formError = $state('');
	let submitting = $state(false);

	// Option lists for the custom Select dropdowns.
	const modeOptions = [
		{ value: 'individual', label: 'Individual (solo async)' },
		{ value: 'heat', label: 'Heat (live lobbies)' }
	];
	const scoringOptions = [
		{ value: 'best_of_n', label: 'Best of N' },
		{ value: 'average_of_n', label: 'Average of N' }
	];
	const lengthTypeOptions = [
		{ value: 'words', label: 'Words (fixed count)' },
		{ value: 'time', label: 'Time (seconds)' }
	];
	const visibilityOptions = [
		{ value: 'unlisted', label: 'Unlisted (join code only)' },
		{ value: 'public', label: 'Public (listed in Discover)' }
	];
	const languageOptions = $derived(data.languages.map((l) => ({ value: l, label: l })));

	$effect(() => {
		if (data.languages.length > 0 && !data.languages.includes(language)) {
			language = data.languages[0];
		}
	});

	function toISO(iso: string): string | null {
		return iso || null;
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
			visibility,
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
	<div class="field">
		<label class="label" for="name">Name</label>
		<input id="name" bind:value={name} required />
		{#if fieldErrors['name']}<small class="field-error">{fieldErrors['name']}</small>{/if}
	</div>

	<div class="row">
		<div class="field">
			<span class="label">Mode</span>
			<Select bind:value={mode} options={modeOptions} />
		</div>
		<div class="field">
			<span class="label">Scoring</span>
			<Select bind:value={scoring} options={scoringOptions} />
		</div>
		<div class="field">
			<label class="label" for="attempts">Attempts (N)</label>
			<input id="attempts" type="number" min="1" max="50" bind:value={attempts} />
			{#if fieldErrors['attempts']}<small class="field-error">{fieldErrors['attempts']}</small>{/if}
		</div>
	</div>

	<div class="row">
		<div class="field">
			<span class="label">Language</span>
			<Select bind:value={language} options={languageOptions} />
		</div>
		<div class="field">
			<span class="label">Length type</span>
			<Select bind:value={lengthType} options={lengthTypeOptions} />
		</div>
		<div class="field">
			<label class="label" for="lengthValue">{lengthType === 'words' ? 'Word count' : 'Seconds'}</label>
			<input id="lengthValue" type="number" min="1" bind:value={lengthValue} />
			{#if fieldErrors['promptConfig.length.value']}
				<small class="field-error">{fieldErrors['promptConfig.length.value']}</small>
			{/if}
		</div>
	</div>

	<div class="row">
		<div class="field">
			<label class="label" for="accuracyFloor">Accuracy floor (0–1)</label>
			<input id="accuracyFloor" type="number" min="0" max="1" step="0.01" bind:value={accuracyFloor} />
		</div>
		<div class="field">
			<label class="label" for="abandonRefundCap">Abandon refund cap</label>
			<input id="abandonRefundCap" type="number" min="0" bind:value={abandonRefundCap} />
		</div>
		<div class="field">
			<span class="label">Visibility</span>
			<Select bind:value={visibility} options={visibilityOptions} />
			<small class="hint">Unlisted competitions are reachable by join code only.</small>
		</div>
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
				<div class="field">
					<span class="label">Opens at</span>
					<DateTimePicker bind:value={opensAt} />
					{#if fieldErrors['timing.opensAt']}<small class="field-error">{fieldErrors['timing.opensAt']}</small>{/if}
				</div>
				<div class="field">
					<span class="label">Closes at</span>
					<DateTimePicker bind:value={closesAt} />
					{#if fieldErrors['timing.closesAt']}<small class="field-error">{fieldErrors['timing.closesAt']}</small>{/if}
				</div>
			</div>
		{:else}
			<div class="row">
				<div class="field">
					<span class="label">Starts at</span>
					<DateTimePicker bind:value={startsAt} />
					{#if fieldErrors['timing.startsAt']}<small class="field-error">{fieldErrors['timing.startsAt']}</small>{/if}
				</div>
				<div class="field">
					<label class="label" for="durationMin">Duration (minutes)</label>
					<input id="durationMin" type="number" min="1" bind:value={durationMin} />
					{#if fieldErrors['timing.durationMs']}<small class="field-error">{fieldErrors['timing.durationMs']}</small>{/if}
				</div>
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
	form input[type='number'],
	form input:not([type]) {
		display: block;
		width: 100%;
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
		color: var(--muted);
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
		padding: 1rem;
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
	.form-error {
		color: var(--error);
	}
</style>
