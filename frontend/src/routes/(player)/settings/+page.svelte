<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { ApiError } from '$lib/api';
	import { profile } from '$lib/profile';
	import Avatar from '$lib/components/Avatar.svelte';

	let { data } = $props();

	let displayName = $state('');
	let username = $state('');
	let avatarUrl = $state('');

	let saving = $state(false);
	let notice = $state('');
	let formError = $state('');
	let fieldErrors = $state<Record<string, string>>({});

	// Avatar upload state.
	let fileInput: HTMLInputElement;
	let uploading = $state(false);
	let avatarError = $state('');

	const dirty = $derived(
		displayName.trim() !== data.player.displayName || username.trim() !== data.player.username
	);

	$effect(() => {
		displayName = data.player.displayName;
		username = data.player.username;
		avatarUrl = data.player.avatarUrl;
	});

	function flash(msg: string) {
		notice = msg;
		setTimeout(() => (notice = ''), 2500);
	}

	function validateUsername(v: string): string {
		if (!/^[a-zA-Z0-9_-]{3,30}$/.test(v.trim()))
			return '3-30 chars: letters, digits, hyphen or underscore';
		return '';
	}

	async function save(e: Event) {
		e.preventDefault();
		formError = '';
		fieldErrors = {};
		const uErr = validateUsername(username);
		if (uErr) {
			fieldErrors = { username: uErr };
			return;
		}
		if (displayName.trim().length === 0 || displayName.trim().length > 120) {
			fieldErrors = { displayName: 'Display name must be 1-120 characters' };
			return;
		}
		saving = true;
		try {
			await profile.update({ displayName: displayName.trim(), username: username.trim().toLowerCase() });
			await invalidateAll();
			flash('Profile saved.');
		} catch (err) {
			if (err instanceof ApiError && err.code === 'USERNAME_TAKEN') {
				fieldErrors = { username: 'That username is taken.' };
			} else if (err instanceof ApiError && err.code === 'VALIDATION') {
				formError = err.message;
			} else {
				formError = 'Could not save profile.';
			}
		} finally {
			saving = false;
		}
	}

	async function onFile(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		if (!file) return;
		avatarError = '';
		uploading = true;
		try {
			const updated = await profile.uploadAvatar(file);
			avatarUrl = updated.avatarUrl;
			await invalidateAll();
			flash('Avatar updated.');
		} catch (err) {
			avatarError = err instanceof ApiError ? err.message : 'Upload failed.';
		} finally {
			uploading = false;
			input.value = '';
		}
	}

	async function resetAvatar() {
		avatarError = '';
		uploading = true;
		try {
			const updated = await profile.resetAvatar();
			avatarUrl = updated.avatarUrl;
			await invalidateAll();
			flash('Avatar reset to GitHub.');
		} catch {
			avatarError = 'Could not reset avatar.';
		} finally {
			uploading = false;
		}
	}
</script>

<svelte:head><title>Edit profile · type</title></svelte:head>

<section class="settings">
	<div class="head-row">
		<h1>Edit profile</h1>
		<a class="muted" href="/u/{data.player.username}">View public profile →</a>
	</div>

	{#if notice}<p class="notice">{notice}</p>{/if}

	<div class="card avatar-card">
		<Avatar src={avatarUrl} name={displayName} size={88} />
		<div class="avatar-actions">
			<h2>Avatar</h2>
			<p class="muted">PNG, JPEG or WebP. Squared and compressed automatically.</p>
			<div class="row">
				<button class="primary" onclick={() => fileInput.click()} disabled={uploading}>
					{uploading ? 'Uploading…' : 'Upload image'}
				</button>
				<button onclick={resetAvatar} disabled={uploading}>Reset to GitHub</button>
			</div>
			{#if avatarError}<small class="field-error">{avatarError}</small>{/if}
			<input
				bind:this={fileInput}
				type="file"
				accept="image/png,image/jpeg,image/webp"
				onchange={onFile}
				hidden
			/>
		</div>
	</div>

	<form class="card" onsubmit={save}>
		{#if formError}<p class="err">{formError}</p>{/if}
		<div class="field">
			<label class="label" for="displayName">Display name</label>
			<input id="displayName" bind:value={displayName} maxlength="120" />
			{#if fieldErrors['displayName']}<small class="field-error">{fieldErrors['displayName']}</small>{/if}
		</div>
		<div class="field">
			<label class="label" for="username">Username</label>
			<input
				id="username"
				bind:value={username}
				onblur={() => (fieldErrors = { ...fieldErrors, username: validateUsername(username) })}
			/>
			<small class="hint">Your profile lives at /u/{username.trim().toLowerCase() || 'username'}</small>
			{#if fieldErrors['username']}<small class="field-error">{fieldErrors['username']}</small>{/if}
		</div>
		<div class="field">
			<span class="label">GitHub handle</span>
			<input value={'@' + data.player.login} disabled />
		</div>
		<button class="primary" type="submit" disabled={saving || !dirty}>
			{saving ? 'Saving…' : 'Save changes'}
		</button>
	</form>
</section>

<style>
	.settings {
		display: flex;
		flex-direction: column;
		gap: 1.25rem;
		max-width: 560px;
	}
	.head-row {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
		gap: 1rem;
	}
	.head-row h1 {
		margin: 0;
		font-size: 1.4rem;
	}
	.avatar-card {
		display: flex;
		align-items: center;
		gap: 1.25rem;
	}
	.avatar-actions {
		display: flex;
		flex-direction: column;
		gap: 0.4rem;
	}
	.avatar-actions h2 {
		margin: 0;
		font-size: 1rem;
	}
	.avatar-actions p {
		margin: 0;
		font-size: 0.85rem;
	}
	.row {
		display: flex;
		gap: 0.5rem;
		margin-top: 0.25rem;
		flex-wrap: wrap;
	}
	form .field:last-of-type {
		margin-bottom: 1rem;
	}
	.notice {
		color: var(--correct);
		margin: 0;
	}
	.err {
		color: var(--error);
	}
</style>
