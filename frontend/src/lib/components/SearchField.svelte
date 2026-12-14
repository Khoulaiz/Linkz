<script lang="ts">
	import Icon from '@iconify/svelte';
	import searchIcon from '@iconify-icons/lucide/search';
	import xIcon from '@iconify-icons/lucide/x';
	import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
	import { onDestroy, onMount } from 'svelte';
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { linkzData, search } from '#lib/data.svelte.ts';
	import { filterBookmarks, findFolder, links, parseQuery } from '#lib/linkz.ts';

	const delay = 200; // ms after the last key stroke
	const maxTabs = 10; // more tabs than this need a confirmation

	let input: HTMLInputElement;
	let confirmButton = $state<HTMLButtonElement>();
	let timer: ReturnType<typeof setTimeout> | undefined;
	/** pending holds the URLs waiting for the user to confirm opening them. */
	let pending = $state<string[]>([]);
	/** blocked counts the tabs the browser's pop-up blocker refused. */
	let blocked = $state(0);

	function apply(now = false) {
		clearTimeout(timer);
		if (now) search.query = search.text;
		else timer = setTimeout(() => (search.query = search.text), delay);
	}

	/** matchingUrls returns the URLs of the bookmarks the current search text shows on this page. */
	function matchingUrls(): string[] {
		const terms = parseQuery(search.text);
		const file = linkzData.file;
		if (!terms.length || !file) return [];
		const id = page.params.id;
		const scope = id ? (findFolder(file.bookmarks, id)?.children ?? []) : file.bookmarks;
		return links(filterBookmarks(scope, terms)).map((b) => b.url!);
	}

	function openTabs(urls: string[]) {
		blocked = 0;
		for (const url of urls) {
			const tab = window.open(url, '_blank');
			if (tab) tab.opener = null;
			else blocked++;
		}
	}

	// Return opens the matches: one in this tab (Shift: a new tab), several in
	// new tabs, and more than maxTabs only after a confirmation.
	function onInputKeydown(e: KeyboardEvent) {
		if (e.key !== 'Enter' || e.isComposing) return;
		e.preventDefault();
		apply(true);
		const urls = matchingUrls();
		if (urls.length === 0) return;
		if (urls.length === 1 && !e.shiftKey) location.assign(urls[0]);
		else if (urls.length > maxTabs) pending = urls;
		else openTabs(urls);
	}

	function confirmOpen() {
		const urls = pending;
		pending = [];
		openTabs(urls);
	}

	function clear() {
		search.text = '';
		blocked = 0;
		apply(true);
		input.focus();
	}

	// Escape clears the search wherever the focus is, unless something else
	// (an open menu or the dialog) handles it.
	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'Escape' || e.defaultPrevented || pending.length || !search.text) return;
		e.preventDefault();
		clear();
	}

	// Ready to type on page load, like a search engine's start page.
	onMount(() => {
		search.focusField = () => input.focus();
		input.focus();
	});
	// Also after picking a folder in the tree, so typing searches it right away.
	// Deferred: SvelteKit's focus reset may clear the selection in a timeout after
	// navigating, which blurs the input in Safari and Firefox.
	afterNavigate(() => setTimeout(() => input?.focus()));
	onDestroy(() => clearTimeout(timer));
	import AddBookmarkButton from './AddBookmarkButton.svelte';

	// New bookmarks go into the folder selected in the tree, if it can take
	// them (it has an id), or else to the top level.
	const selected = $derived(
		page.params.id && linkzData.file
			? findFolder(linkzData.file.bookmarks, page.params.id)
			: undefined
	);
</script>

<svelte:window {onkeydown} />

<!-- The button adds a bookmark to the selected folder. It sits beside the search
     from lg on, and below it at md and smaller. px-3 matches the padding of the
     card panel, so both line up. -->
<div class="mb-6 flex flex-col items-start gap-3 px-3 lg:flex-row lg:items-center">
	<search class="relative block w-full min-w-0 lg:flex-1">
		<Icon
			icon={searchIcon}
			class="pointer-events-none absolute top-1/2 left-5 size-5 -translate-y-1/2 text-surface-600-400"
			aria-hidden="true"
		/>
		<input
			type="search"
			class="input rounded-full py-3 ps-13 pe-14 text-lg shadow-sm [&::-webkit-search-cancel-button]:appearance-none"
			placeholder="Search bookmarks, #word searches tags"
			aria-label="Search bookmarks"
			aria-describedby="search-hint"
			autocomplete="off"
			spellcheck="false"
			bind:this={input}
			bind:value={search.text}
			oninput={() => apply()}
			onkeydown={onInputKeydown}
		/>
		{#if search.text}
			<!-- Replaces the browser's tiny clear button, which is hidden above. -->
			<button
				type="button"
				class="absolute top-1/2 right-2 btn-icon size-10 -translate-y-1/2 rounded-full hover:preset-tonal"
				aria-label="Clear search"
				title="Clear search (Esc)"
				onclick={clear}
			>
				<Icon icon={xIcon} class="size-5" aria-hidden="true" />
			</button>
		{/if}
		<span id="search-hint" class="sr-only">
			Return opens the matching bookmarks, Shift Return opens a single match in a new tab.
		</span>
	</search>
	<AddBookmarkButton
		parent={selected?.guid ?? ''}
		name={selected?.guid ? selected.title || 'Untitled folder' : 'All bookmarks'}
	/>
</div>

{#if blocked}
	<div class="mb-4 card preset-tonal-warning p-3 text-sm" role="alert">
		The browser blocked {blocked === 1 ? '1 tab' : `${blocked} tabs`}. Allow pop-ups for this site
		to open several bookmarks at once.
	</div>
{/if}

<Dialog
	open={pending.length > 0}
	onOpenChange={(e) => {
		if (!e.open) pending = [];
	}}
	role="alertdialog"
	initialFocusEl={() => confirmButton ?? null}
	finalFocusEl={() => input}
>
	<Portal>
		<Dialog.Backdrop class="fixed inset-0 z-50 bg-surface-950/50" />
		<Dialog.Positioner class="fixed inset-0 z-50 flex items-center justify-center p-4">
			<Dialog.Content class="w-full max-w-md space-y-4 card bg-surface-100-900 p-6 shadow-xl">
				<Dialog.Title class="h4">Open {pending.length} bookmarks?</Dialog.Title>
				<Dialog.Description class="text-surface-700-300">
					This opens {pending.length} new tabs, one for each matching bookmark. Press Return to open them
					or Esc to cancel.
				</Dialog.Description>
				<footer class="flex justify-end gap-2">
					<Dialog.CloseTrigger class="btn preset-tonal">Cancel</Dialog.CloseTrigger>
					<button
						type="button"
						class="btn preset-filled-primary-500"
						bind:this={confirmButton}
						onclick={confirmOpen}
					>
						Open {pending.length} tabs
					</button>
				</footer>
			</Dialog.Content>
		</Dialog.Positioner>
	</Portal>
</Dialog>
