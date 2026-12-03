<script lang="ts">
	import { linkzData } from '#lib/data.svelte.ts';
	import FilteredBookmarks from '#lib/components/FilteredBookmarks.svelte';
</script>

<svelte:head>
	<title>Linkz</title>
</svelte:head>

<!-- The layout renders this page only once the file is loaded. -->
<FilteredBookmarks bookmarks={linkzData.file?.bookmarks ?? []} />
