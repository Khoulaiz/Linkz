<script lang="ts">
	import Icon from '@iconify/svelte';
	import pinIcon from '@iconify-icons/lucide/pin';
	import { search, sorting } from '#lib/data.svelte.ts';
	import { filterBookmarks, sortLinks, type Bookmark } from '#lib/linkz.ts';
	import LinkCard from './LinkCard.svelte';

	// The pinned bookmarks, headed like a folder page; they stay in their
	// folders too. Hidden when nothing pinned matches the search.
	let { pinned }: { pinned: Bookmark[] } = $props();

	const shown = $derived(sortLinks(filterBookmarks(pinned, search.terms), sorting.mode));
</script>

{#if shown.length}
	<section class="mb-8" aria-labelledby="pinned-heading">
		<header class="mb-6 flex items-center gap-3">
			<Icon
				icon={pinIcon}
				class="size-5 shrink-0 text-primary-500 [&_path]:fill-current"
				aria-hidden="true"
			/>
			<h2 id="pinned-heading" class="h3">Pinned</h2>
			<span class="badge preset-tonal-surface text-xs">{shown.length}</span>
		</header>
		<div class="link-grid">
			{#each shown as bookmark, i (bookmark.guid || i)}
				<LinkCard {bookmark} />
			{/each}
		</div>
	</section>
{/if}
