// Shared session helpers used by both the player and organizer shells.
import { invalidateAll, goto } from '$app/navigation';

export async function logout() {
	await fetch('/auth/github/logout', { method: 'POST', credentials: 'include' });
	await invalidateAll();
	await goto('/');
}
