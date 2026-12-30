<script lang="ts">
	import Icon from '@iconify/svelte';
	import pinIcon from '@iconify-icons/lucide/pin';
	import { drag, linkzData, pinnedTitles, search, sorting } from '#lib/data.svelte.ts';
	import {
		filterBookmarks,
		hostname,
		openable,
		siteOf,
		sortLinks,
		type Bookmark
	} from '#lib/linkz.ts';
	import Favicon from './Favicon.svelte';
	import Highlight from './Highlight.svelte';

	// The pinned bookmarks as a toolbar: only the icon, or the title if there
	// is none; with pinnedTitles always the title. Their full cards are in their folders and on the Pinned page.
	// Hidden when nothing pinned matches the search.
	let { pinned }: { pinned: Bookmark[] } = $props();

	const shown = $derived(sortLinks(filterBookmarks(pinned, search.terms), sorting.mode));

	// Like a card, it can be dropped on a folder in the tree; the browser adds the URL.
	function ondragstart(e: DragEvent, bookmark: Bookmark) {
		if (!bookmark.guid || !linkzData.write || !e.dataTransfer) return;
		e.dataTransfer.effectAllowed = 'all';
		drag.guid = bookmark.guid;
	}
</script>

{#if shown.length}
	<!-- pe-32 keeps clear of the sort button (see the layout). -->
	<section class="mb-6 flex items-start gap-2 pe-32" aria-labelledby="pinned-heading">
		<h2 id="pinned-heading" class="flex h-8 items-center" title="Pinned">
			<Icon
				icon={pinIcon}
				class="size-5 shrink-0 text-primary-500 [&_path]:fill-current"
				aria-hidden="true"
			/>
			<span class="sr-only">Pinned</span>
		</h2>
		<ul class="flex min-w-0 flex-wrap gap-1">
			{#each shown as bookmark, i (bookmark.guid || i)}
				{@const url = bookmark.url ?? ''}
				{@const site = siteOf(url)}
				{@const title = bookmark.title || hostname(url)}
				<li class="max-w-full">
					<a
						href={openable(url)}
						target="_blank"
						rel="noopener noreferrer"
						class="flex h-8 max-w-48 min-w-8 items-center justify-center gap-1.5 rounded-base px-1.5 text-sm hover:preset-tonal-primary"
						title="{title}&#10;{url}"
						aria-label={title}
						ondragstart={(e) => ondragstart(e, bookmark)}
						ondragend={() => (drag.guid = undefined)}
					>
						{#snippet text()}
							<span class="truncate"><Highlight text={title} /></span>
						{/snippet}
						{#key site}
							{#if site}
								<Favicon
									{url}
									{site}
									class="size-5 shrink-0"
									fallback={pinnedTitles.shown ? undefined : text}
								/>
							{/if}
						{/key}
						{#if pinnedTitles.shown || !site}
							{@render text()}
						{/if}
					</a>
				</li>
			{/each}
		</ul>
	</section>
{/if}
