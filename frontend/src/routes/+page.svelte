<script lang="ts">
	import { linkzData } from '#lib/data.svelte.ts';
	import BookmarkTree from '#lib/components/BookmarkTree.svelte';
</script>

<svelte:head>
	<title>Linkz</title>
</svelte:head>

<!-- The layout renders this page only once the file is loaded. -->
{#if linkzData.file?.bookmarks.length}
	<BookmarkTree bookmarks={linkzData.file.bookmarks} />
{:else}
	<p class="py-12 text-center text-surface-600-400">This linkz file has no bookmarks yet.</p>
{/if}
