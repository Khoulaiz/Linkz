<script lang="ts">
	import { Accordion } from '@skeletonlabs/skeleton-svelte';
	import { bookmarkKey, countBookmarks, isFolder, type Bookmark } from '#lib/linkz.ts';
	import { linkzData } from '#lib/data.svelte.ts';
	import LinkCard from './LinkCard.svelte';
	import AddBookmarkButton from './AddBookmarkButton.svelte';
	import Highlight from './Highlight.svelte';
	import BookmarkTree from './BookmarkTree.svelte';

	let { bookmarks, path = 'root' }: { bookmarks: Bookmark[]; path?: string } = $props();

	const links = $derived(bookmarks.filter((b) => !isFolder(b)));
	const folders = $derived(
		bookmarks
			.map((b, i) => ({ bookmark: b, key: bookmarkKey(b, path, i) }))
			.filter(({ bookmark }) => isFolder(bookmark))
	);
	// All folders start open.
	const openFolders = $derived(folders.map((f) => f.key));
</script>

{#if links.length}
	<div class="link-grid">
		{#each links as link, i (link.guid || i)}
			<LinkCard bookmark={link} />
		{/each}
	</div>
{/if}

{#if folders.length}
	<Accordion multiple defaultValue={openFolders} class="space-y-3 {links.length ? 'mt-6' : ''}">
		{#each folders as { bookmark, key } (key)}
			<Accordion.Item
				value={key}
				class="card preset-outlined-surface-200-800 bg-surface-100-900/40"
			>
				<!-- The + sits beside the trigger: a button cannot hold another. -->
				<div class="flex items-center pe-3">
					<Accordion.ItemTrigger class="flex min-w-0 flex-1 items-center gap-3 px-4 py-3 text-left">
						<Accordion.ItemIndicator
							class="text-surface-600-400 transition-transform data-[state=open]:rotate-90"
						>
							<svg
								viewBox="0 0 24 24"
								class="size-4"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
								aria-hidden="true"
							>
								<path d="m9 18 6-6-6-6" />
							</svg>
						</Accordion.ItemIndicator>
						<svg
							viewBox="0 0 24 24"
							class="size-5 shrink-0 text-primary-500"
							fill="currentColor"
							aria-hidden="true"
						>
							<path
								d="M3 6a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"
							/>
						</svg>
						<span class="flex-1 font-semibold">
							<Highlight text={bookmark.title || 'Untitled folder'} />
						</span>
						<span class="badge preset-tonal-surface text-xs">
							{countBookmarks(bookmark.children!).links}
						</span>
					</Accordion.ItemTrigger>
					{#if bookmark.guid}
						<AddBookmarkButton parent={bookmark.guid} name={bookmark.title || 'Untitled folder'} />
					{/if}
				</div>
				<Accordion.ItemContent class="px-4 pb-4">
					{#if bookmark.notes}
						<p class="mb-3 text-sm whitespace-pre-line text-surface-700 dark:text-surface-200">
							<Highlight text={bookmark.notes} />
						</p>
					{/if}
					{#if bookmark.url}
						<!-- A folder can carry its own link too; show it first. -->
						<div class="mb-3 link-grid">
							<LinkCard bookmark={{ ...bookmark, children: undefined }} />
						</div>
					{/if}
					{#if bookmark.children!.length}
						<BookmarkTree bookmarks={bookmark.children!} path={key} />
					{:else}
						<p class="text-sm text-surface-600-400">
							This folder is empty.{#if linkzData.write}{' '}Drag a card onto it in the folder list
								to fill it.{/if}
						</p>
					{/if}
				</Accordion.ItemContent>
			</Accordion.Item>
		{/each}
	</Accordion>
{/if}
