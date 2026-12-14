<script lang="ts">
	import { linkzData } from '#lib/data.svelte.ts';
	import { countBookmarks } from '#lib/linkz.ts';
	import FilteredBookmarks from '#lib/components/FilteredBookmarks.svelte';
</script>

<svelte:head>
	<title>Linkz</title>
</svelte:head>

<!-- The layout renders this page only once the file is loaded. -->
<header class="mb-6 flex items-center gap-3">
	<h2 class="h3">All bookmarks</h2>
	<span class="badge preset-tonal-surface text-xs">
		{countBookmarks(linkzData.file?.bookmarks ?? []).links}
	</span>
</header>
<FilteredBookmarks bookmarks={linkzData.file?.bookmarks ?? []} />
