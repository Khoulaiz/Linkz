<script lang="ts">
	// /ui/new?url=…&title=…&notes=…&tags=a,b&folder=… opens the New bookmark
	// dialog with these fields filled in; all are optional. A URL that is
	// saved already opens that bookmark for editing instead. Closing the
	// dialog leads to all bookmarks.
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { editing, linkzData } from '#lib/data.svelte.ts';
	import { findByUrl, readNewBookmark } from '#lib/linkz.ts';
	import FilteredBookmarks from '#lib/components/FilteredBookmarks.svelte';

	let heading = $state<HTMLElement>();
	/** opened is set once the dialog was opened from the query. */
	let opened = $state(false);

	$effect(() => {
		const file = linkzData.file;
		if (!file || linkzData.write !== true || !heading || opened) return;
		const el = heading;
		untrack(() => {
			const { draft, folder } = readNewBookmark(page.url.searchParams, file.bookmarks);
			const saved = draft.url ? findByUrl(file.bookmarks, draft.url) : undefined;
			if (saved) {
				editing.open(saved, el, 'This URL is saved already, so its bookmark opens for editing.');
			} else {
				editing.create(folder, el, 'link', draft);
			}
			opened = true;
		});
	});

	// The dialog is closed again: saved or cancelled.
	$effect(() => {
		if (opened && editing.bookmark === undefined && editing.parent === undefined) {
			void goto(resolve('/'), { replaceState: true });
		}
	});
</script>

<svelte:head>
	<title>New bookmark · Linkz</title>
</svelte:head>

<h2 class="sr-only" tabindex="-1" bind:this={heading}>New bookmark</h2>
{#if linkzData.write === false && !linkzData.upgradeRequired}
	<div class="mb-6 card preset-tonal-warning p-4">
		<p>Adding bookmarks needs the write password.</p>
		<a
			class="mt-2 btn preset-filled-primary-500 btn-sm"
			href="/login?next={encodeURIComponent(page.url.pathname + page.url.search)}"
			rel="external"
		>
			Sign in to add it
		</a>
	</div>
{/if}
<!-- The layout renders this page only once the file is loaded. -->
<FilteredBookmarks bookmarks={linkzData.file?.bookmarks ?? []} />
