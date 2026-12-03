<script lang="ts">
	import Icon from '@iconify/svelte';
	import searchX from '@iconify-icons/lucide/search-x';
	import { resolve } from '$app/paths';
	import { linkzData, search } from '#lib/data.svelte.ts';
	import { countBookmarks, filterBookmarks, type Bookmark } from '#lib/linkz.ts';
	import BookmarkTree from './BookmarkTree.svelte';

	let {
		bookmarks,
		path,
		/** inFolder is set on a folder page, where the search covers only that folder. */
		inFolder = false
	}: { bookmarks: Bookmark[]; path?: string; inFolder?: boolean } = $props();

	const shown = $derived(filterBookmarks(bookmarks, search.terms));
	const count = $derived(countBookmarks(shown).links);
	const caseSensitive = $derived(search.terms.some((t) => !t.re.flags.includes('i')));
</script>

{#if search.terms.length && shown.length}
	<p class="mb-4 text-sm text-surface-600-400" aria-live="polite">
		{count === 1 ? '1 bookmark matches' : `${count} bookmarks match`}
		“{search.query.trim()}”{inFolder ? ' in this folder' : ''}
	</p>
{/if}

{#if shown.length}
	<!-- Remount on each search so every folder with results is open. -->
	{#key search.query}
		<BookmarkTree bookmarks={shown} {path} />
	{/key}
{:else if search.terms.length}
	<div class="flex flex-col items-center gap-2 py-16 text-center">
		<Icon icon={searchX} class="size-12 text-surface-400-600" aria-hidden="true" />
		<p class="h5">Nothing matches “{search.query.trim()}”</p>
		<p class="max-w-md text-sm text-surface-600-400">
			A bookmark is shown only if its title, URL or notes contain every word you typed, and its tags
			every #word. Try fewer or shorter words{#if inFolder}, or <a
					class="anchor"
					href={resolve('/')}
				>
					search all bookmarks
				</a>{/if}. {#if caseSensitive}
				Mixed upper and lower case makes the search case sensitive.{/if}
			Press Esc to clear the search.
		</p>
	</div>
{:else}
	<p class="py-12 text-center text-surface-600-400">
		{#if inFolder}
			This folder is empty.{#if linkzData.write}{' '}Drag a card onto it in the folder list to fill
				it.{/if}
		{:else}
			There are no bookmarks here yet.
		{/if}
	</p>
{/if}
