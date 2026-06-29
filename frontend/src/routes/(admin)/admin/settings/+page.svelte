<script lang="ts">
	import { onMount, getContext } from 'svelte';
	import { ApiError } from '$lib/api';
	import { admin } from '$lib/admin';
	import type { AdminSettings } from '$lib/types';

	const onUnauthed = getContext<() => void>('admin-unauthed');

	let settings = $state<AdminSettings | null>(null);
	let notice = $state('');
	let error = $state('');

	onMount(load);

	async function load() {
		try {
			settings = await admin.settings();
		} catch (e) {
			if (e instanceof ApiError && e.status === 401) onUnauthed();
			else error = 'Could not load settings.';
		}
	}

	function flash(msg: string) {
		notice = msg;
		setTimeout(() => (notice = ''), 2500);
	}

	async function update(key: keyof AdminSettings, value: boolean) {
		if (!settings) return;
		const prev = settings[key];
		settings = { ...settings, [key]: value };
		try {
			settings = await admin.updateSettings({ [key]: value });
			flash('Saved.');
		} catch {
			settings = { ...settings, [key]: prev };
			error = 'Could not save settings.';
		}
	}
</script>

<h1>Server settings</h1>
{#if notice}<p class="notice">{notice}</p>{/if}
{#if error}<p class="err">{error}</p>{/if}

{#if settings}
	<div class="toggles">
		<label class="toggle">
			<input
				type="checkbox"
				checked={settings.hosting_locked}
				onchange={(e) => update('hosting_locked', e.currentTarget.checked)}
			/>
			<span>
				<strong>Lock hosting</strong>
				<small class="muted">
					When ON, only admin-granted organizers can host. When OFF (default), any signed-in
					user can host a competition.
				</small>
			</span>
		</label>
		<label class="toggle">
			<input
				type="checkbox"
				checked={settings.public_feed_enabled}
				onchange={(e) => update('public_feed_enabled', e.currentTarget.checked)}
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
				onchange={(e) => update('login_enabled', e.currentTarget.checked)}
			/>
			<span>
				<strong>Logins enabled</strong>
				<small class="muted">When off, new sign-ins are blocked; existing sessions keep working.</small>
			</span>
		</label>
	</div>
{:else if !error}
	<p class="muted">Loading…</p>
{/if}

<style>
	h1 {
		margin: 0 0 1rem;
		font-size: 1.4rem;
	}
	.toggles {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
		max-width: 560px;
	}
	.toggle {
		display: flex;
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
		gap: 0.15rem;
	}
	.notice {
		color: var(--correct);
	}
	.err {
		color: var(--error);
	}
</style>
