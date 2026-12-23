<script lang="ts">
	import {
		bookmarkKey,
		countBookmarks,
		folderExpires,
		isFolder,
		sortLinks,
		type Bookmark
	} from '#lib/linkz.ts';
	import { linkzData, sorting } from '#lib/data.svelte.ts';
	import LinkCard from './LinkCard.svelte';
	import Highlight from './Highlight.svelte';
	import Hourglass from './Hourglass.svelte';
	import BookmarkTree from './BookmarkTree.svelte';

	let {
		bookmarks,
		path = 'root',
		/** level is the heading level of the folders here; subfolders get the next one. */
		level = 2
	}: { bookmarks: Bookmark[]; path?: string; level?: number } = $props();

	const links = $derived(
		sortLinks(
			bookmarks.filter((b) => !isFolder(b)),
			sorting.mode
		)
	);
	const folders = $derived(
		bookmarks
			.map((b, i) => ({ bookmark: b, key: bookmarkKey(b, path, i) }))
			.filter(({ bookmark }) => isFolder(bookmark))
	);
	// Headed like a folder page (h3 size) at the top, smaller further down.
	const tag = $derived(`h${Math.min(level, 6)}`);
	const size = $derived(level <= 2 ? 'h3' : level === 3 ? 'h4' : 'h5');
</script>

{#if links.length}
	<div class="link-grid">
		{#each links as link, i (link.guid || i)}
			<LinkCard bookmark={link} />
		{/each}
	</div>
{/if}

{#each folders as { bookmark, key }, i (key)}
	<section class={links.length || i ? 'mt-8' : ''}>
		<header class="mb-6 flex flex-col gap-1">
			<div class="flex items-center gap-3">
				<svg
					viewBox="0 0 24 24"
					class="size-5 shrink-0 text-primary-500"
					fill="currentColor"
					aria-hidden="true"
				>
					<path d="M3 6a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />
				</svg>
				<svelte:element this={tag} class={size}>
					<Highlight text={bookmark.title || 'Untitled folder'} />
				</svelte:element>
				<span class="badge preset-tonal-surface text-xs">
					{countBookmarks(bookmark.children!).links}
				</span>
				{#if bookmark.defaultExpireDays}
					<Hourglass text={folderExpires(bookmark.defaultExpireDays)} />
				{/if}
			</div>
			{#if bookmark.notes}
				<p class="text-sm whitespace-pre-line text-surface-700 dark:text-surface-200">
					<Highlight text={bookmark.notes} />
				</p>
			{/if}
		</header>
		{#if bookmark.url}
			<!-- A folder can carry its own link too; show it first. -->
			<div class="mb-6 link-grid">
				<LinkCard bookmark={{ ...bookmark, children: undefined }} />
			</div>
		{/if}
		{#if bookmark.children!.length}
			<BookmarkTree bookmarks={bookmark.children!} path={key} level={level + 1} />
		{:else}
			<p class="text-sm text-surface-600-400">
				This folder is empty.{#if linkzData.write}{' '}Drag a card onto it in the folder list to
					fill it.{/if}
			</p>
		{/if}
	</section>
{/each}
