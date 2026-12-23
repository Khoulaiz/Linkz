<script lang="ts">
	import { resolve } from '$app/paths';
	import { linkzData, search } from '#lib/data.svelte.ts';
	import { countBookmarks, findFolder, folderExpires, matches } from '#lib/linkz.ts';
	import FilteredBookmarks from '#lib/components/FilteredBookmarks.svelte';
	import Hourglass from '#lib/components/Hourglass.svelte';
	import LinkCard from '#lib/components/LinkCard.svelte';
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
			<svg
				viewBox="0 0 24 24"
				class="size-5 shrink-0 text-primary-500"
				fill="currentColor"
				aria-hidden="true"
			>
				<path d="M3 6a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />
			</svg>
			<h2 class="h3">{title}</h2>
			<span class="badge preset-tonal-surface text-xs">
				{countBookmarks(folder.children!).links}
			</span>
			{#if folder.defaultExpireDays}
				<Hourglass text={folderExpires(folder.defaultExpireDays)} />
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
