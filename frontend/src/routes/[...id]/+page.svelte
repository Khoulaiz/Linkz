<script lang="ts">
	import { resolve } from '$app/paths';
	import { linkzData, search } from '#lib/data.svelte.ts';
	import { countBookmarks, findFolder, matches } from '#lib/linkz.ts';
	import FilteredBookmarks from '#lib/components/FilteredBookmarks.svelte';
	import LinkCard from '#lib/components/LinkCard.svelte';
	import AddBookmarkButton from '#lib/components/AddBookmarkButton.svelte';
	import type { PageProps } from './$types';

	let { params }: PageProps = $props();

	// The layout renders this page only once the file is loaded.
	const folder = $derived(
		linkzData.file ? findFolder(linkzData.file.bookmarks, params.id) : undefined
	);
	const title = $derived(folder?.title || 'Untitled folder');
</script>

<svelte:head>
	<title>{folder ? `${title} · Linkz` : 'Folder not found · Linkz'}</title>
</svelte:head>

{#if folder}
	<header class="mb-6 flex flex-col gap-1">
		<div class="flex items-center gap-3">
			<h2 class="h3">{title}</h2>
			<span class="badge preset-tonal-surface text-xs">
				{countBookmarks(folder.children!).links}
			</span>
			{#if folder.guid}
				<AddBookmarkButton parent={folder.guid} name={title} class="ms-auto size-8" />
			{/if}
		</div>
		{#if folder.notes}
			<p class="text-sm whitespace-pre-line text-surface-700 dark:text-surface-200">
				{folder.notes}
			</p>
		{/if}
	</header>
	{#if folder.url && matches(folder, search.terms)}
		<!-- A folder can carry its own link too; show it first. -->
		<div class="mb-6 link-grid">
			<LinkCard bookmark={{ ...folder, children: undefined }} />
		</div>
	{/if}
	<FilteredBookmarks bookmarks={folder.children!} path={params.id} inFolder />
{:else}
	<div class="card preset-tonal-warning p-4" role="alert">
		<p class="font-semibold">Folder not found</p>
		<p class="text-sm">
			There is no folder with the id “{params.id}”.
			<a class="anchor" href={resolve('/')}>Show all bookmarks</a>
		</p>
	</div>
{/if}
