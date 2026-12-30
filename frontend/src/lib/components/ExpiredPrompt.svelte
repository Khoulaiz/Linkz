<script lang="ts">
	import { linkzData } from '#lib/data.svelte.ts';
	import {
		deleteBookmark,
		editBookmark,
		expiredBookmarks,
		hostname,
		localDay,
		openable,
		type LinkzFile
	} from '#lib/linkz.ts';
	import ExpireField from './ExpireField.svelte';

	// Asks what to do with expired bookmarks, one after the other, but only
	// when the user has not touched the page for a while. It blocks nothing and
	// takes no focus, so no key can answer it by accident, and it hides again
	// when the user goes on working. Without an answer nothing changes.
	const idleMs = 60_000;

	/** now is when the page was last idle; bookmarks expired by then are asked about. */
	let now = $state(new Date());
	let asking = $state(false);

	const expired = $derived(expiredBookmarks(linkzData.file?.bookmarks ?? [], now));
	const current = $derived(expired[0]);
	const guid = $derived(current?.guid);

	/** date is the new expiration, "" for none. */
	let date = $state('');
	let busy = $state(false);
	let error = $state('');
	let panel = $state<HTMLElement>();

	// Another bookmark is another question; without one, wait to be idle again.
	// Only guid counts: a reload of the file must not reset a chosen date.
	$effect.pre(() => {
		date = error = '';
		if (!guid) asking = false;
	});

	$effect(() => {
		let timer: ReturnType<typeof setTimeout>;
		function wait() {
			clearTimeout(timer);
			timer = setTimeout(() => {
				now = new Date();
				// A hidden page would greet the user with the question on return.
				asking ||=
					!document.hidden &&
					!document.querySelector('[data-scope=dialog][data-part=content][data-state=open]');
				wait();
			}, idleMs);
		}
		function active(e: Event) {
			wait();
			const target = e.target instanceof Element ? e.target : undefined;
			// The calendar of the date field is outside the panel. Tab must be
			// able to reach the panel.
			const working =
				e.type !== 'pointermove' &&
				!(e instanceof KeyboardEvent && ['Tab', 'Shift'].includes(e.key)) &&
				!panel?.contains(target ?? null) &&
				!target?.closest('[data-scope=date-picker]');
			if (working) asking = false;
		}
		const events = ['pointermove', 'pointerdown', 'keydown', 'wheel', 'visibilitychange'];
		// Capture: some handlers stop their events.
		const options = { capture: true, passive: true };
		for (const e of events) document.addEventListener(e, active, options);
		wait();
		return () => {
			clearTimeout(timer);
			for (const e of events) document.removeEventListener(e, active, options);
		};
	});

	/** decide runs change; the next expired bookmark follows once it is saved. */
	async function decide(e: MouseEvent, change: () => Promise<LinkzFile>) {
		// The second click of a double click would answer for the next bookmark.
		if (busy || e.detail > 1) return;
		busy = true;
		error = '';
		try {
			linkzData.file = await change();
		} catch (err) {
			error = `Could not save: ${err instanceof Error ? err.message : String(err)}`;
		} finally {
			busy = false;
		}
	}
</script>

{#if asking && linkzData.write && current && guid}
	{@const { title = '', notes = '', url = '', expireDate = '' } = current}
	<!-- A new element for each bookmark, so no button keeps the focus. -->
	{#key guid}
		<section
			bind:this={panel}
			class="fixed inset-x-4 bottom-4 z-30 mx-auto max-w-lg space-y-4 card border border-surface-300-700 bg-surface-100-900 p-6 shadow-xl"
			aria-labelledby="expired-heading"
		>
			<div class="space-y-1" role="status">
				<h2 id="expired-heading" class="h5">Do you still need this bookmark?</h2>
				<p class="break-words">
					<a
						href={openable(url)}
						target="_blank"
						rel="noopener noreferrer"
						class="anchor"
						title={url}
					>
						{title || hostname(url)}
					</a>
				</p>
				<p class="text-sm text-surface-600-400">
					It expired on {localDay(expireDate)}.
					{#if expired.length > 1}{expired.length - 1} more expired.{/if}
				</p>
			</div>
			<ExpireField bind:date />
			{#if error}
				<p class="card preset-tonal-error p-2 text-sm" role="alert">{error}</p>
			{/if}
			<!-- No button stands out: there is no default answer. -->
			<div class="flex flex-wrap gap-2">
				<button
					type="button"
					class="btn preset-tonal"
					disabled={busy}
					onclick={(e) => decide(e, () => deleteBookmark(guid))}
				>
					Delete
				</button>
				<button
					type="button"
					class="btn preset-tonal"
					disabled={busy}
					onclick={(e) =>
						decide(e, () => editBookmark(guid, current, { title, notes, expireDate: date }))}
				>
					{date ? `Keep until ${localDay(date)}` : 'Keep forever'}
				</button>
			</div>
		</section>
	{/key}
{/if}
