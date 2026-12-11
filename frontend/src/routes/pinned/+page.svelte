<script lang="ts">
	import { linkzData } from '#lib/data.svelte.ts';
	import { pinnedBookmarks } from '#lib/linkz.ts';
	import FilteredBookmarks from '#lib/components/FilteredBookmarks.svelte';

	// The layout renders this page only once the file is loaded.
	const pinned = $derived(pinnedBookmarks(linkzData.file?.bookmarks ?? []));
</script>

<svelte:head>
	<title>Pinned · Linkz</title>
</svelte:head>

<header class="mb-6 flex items-center gap-3">
	<h2 class="h3">Pinned</h2>
	<span class="badge preset-tonal-surface text-xs">{pinned.length}</span>
</header>
{#if pinned.length}
	<FilteredBookmarks bookmarks={pinned} inFolder />
{:else}
	<p class="py-12 text-center text-surface-600-400">
		Nothing is pinned yet.{#if linkzData.write}{' '}Click the pin on a card to show it here.{/if}
	</p>
{/if}
