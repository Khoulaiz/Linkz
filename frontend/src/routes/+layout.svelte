<script lang="ts">
	import './layout.css';
	import favicon from '#lib/assets/favicon.svg';
	import { AppBar, Toast } from '@skeletonlabs/skeleton-svelte';
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { countBookmarks, findFolder, folderTree, pinnedBookmarks } from '#lib/linkz.ts';
	import { linkzData, loadOnce, toaster } from '#lib/data.svelte.ts';
	import FolderTree from '#lib/components/FolderTree.svelte';
	import TagList from '#lib/components/TagList.svelte';
	import PinnedSection from '#lib/components/PinnedSection.svelte';
	import ExpiredPrompt from '#lib/components/ExpiredPrompt.svelte';
	import EditDialog from '#lib/components/EditDialog.svelte';
	import SearchField from '#lib/components/SearchField.svelte';
	import AppearanceControls from '#lib/components/AppearanceControls.svelte';
	import BookmarkletDialog from '#lib/components/BookmarkletDialog.svelte';
	import SettingsDialog from '#lib/components/SettingsDialog.svelte';
	import UpdateDialog from '#lib/components/UpdateDialog.svelte';
	import SortToggle from '#lib/components/SortToggle.svelte';
	import FolderDrawer from '#lib/components/FolderDrawer.svelte';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	// Pages are prerendered as empty shells; data and controls need the browser.
	let mounted = $state(false);
	let updatesOpen = $state(false);
	onMount(() => {
		mounted = true;
		loadOnce();
	});

	const file = $derived(linkzData.file);
	// A reverse proxy can make a remote request look local to the server.
	const localAccess = $derived(
		['localhost', '127.0.0.1', '[::1]'].includes(page.url.hostname) ? linkzData.access : undefined
	);
	const counts = $derived(file ? countBookmarks(file.bookmarks) : undefined);
	const folders = $derived(file ? folderTree(file.bookmarks) : []);
	// The folder shown by /ui/<id>; undefined on the root route.
	const selected = $derived(page.params.id);
	const pinnedView = $derived(page.route.id === '/pinned');
	const pinned = $derived(file ? pinnedBookmarks(file.bookmarks) : []);
	// The bookmarks the page shows, for the tag list.
	const shown = $derived.by(() => {
		if (pinnedView) return pinned;
		if (!file || !selected) return file?.bookmarks ?? [];
		const folder = findFolder(file.bookmarks, selected);
		return folder ? [folder] : [];
	});

	// Panels for the folder tree and the cards; main gives them its background.
	const panel = 'relative rounded-container p-3';
</script>

{#snippet sidebar()}
	<FolderTree {folders} {selected} {pinnedView} pinned={pinned.length} total={counts?.links ?? 0} />
	<TagList bookmarks={shown} />
{/snippet}

<svelte:head>
	<link rel="icon" href={favicon} type="image/svg+xml" />
</svelte:head>

<!-- A full-height column, so main's background reaches the bottom of the window. -->
<div class="flex min-h-dvh flex-col">
	<AppBar class="sticky top-0 z-20 border-b border-surface-200-800 bg-surface-100-900">
		<AppBar.Toolbar class="grid w-full grid-cols-[1fr_auto] items-center px-4">
			<AppBar.Headline class="flex items-center gap-3">
				<span class="flex items-center gap-2">
					<svg viewBox="0 0 64 64" class="size-6 shrink-0" aria-hidden="true" data-linkz-logo>
						<rect width="64" height="64" rx="15" fill="var(--color-primary-500)" />
						<path
							d="M23 14.5 A4.5 4.5 0 0 1 27.5 10 H46.5 A4.5 4.5 0 0 1 51 14.5 V42.5 A1.5 1.5 0 0 1 48.6 43.7 L44 40.3 V24.5 A7.5 7.5 0 0 0 36.5 17 H23 V14.5 Z"
							fill="var(--color-primary-contrast-500)"
							fill-opacity="0.55"
						/>
						<path
							data-fg
							d="M17.5 20 H36.5 A4.5 4.5 0 0 1 41 24.5 V52.5 A1.5 1.5 0 0 1 38.6 53.7 L27 45 L15.4 53.7 A1.5 1.5 0 0 1 13 52.5 V24.5 A4.5 4.5 0 0 1 17.5 20 Z"
							fill="var(--color-primary-contrast-500)"
						/>
					</svg>
					<!-- On a phone, the version goes below the title: no room next to it. -->
					<span class="flex max-md:flex-col md:items-center md:gap-2">
						<h1 class="h4 max-md:leading-tight">Linkz</h1>
						{#if localAccess?.installation}
							<UpdateDialog
								version={localAccess.version}
								installation={localAccess.installation}
								bind:open={updatesOpen}
							/>
						{:else if linkzData.version}
							<!-- Without the commit, which the tooltip shows. -->
							<span
								class="text-xs text-surface-600-400 max-md:leading-none"
								title="Linkz {linkzData.version}"
							>
								{linkzData.version.split(' ')[0]}
							</span>
						{/if}
					</span>
				</span>
				{#if counts}
					<!-- No room next to the buttons on a phone. -->
					<span class="text-sm text-surface-600-400 max-md:hidden">
						{counts.links} bookmarks · {counts.folders} folders
					</span>
				{/if}
			</AppBar.Headline>
			<AppBar.Trail class="flex items-center gap-2">
				{#if linkzData.write === false && !linkzData.upgradeRequired}
					<!-- Outside the app: the server asks for the write password and comes back. -->
					<a
						href="/login?next={encodeURIComponent(page.url.pathname)}"
						rel="external"
						class="btn preset-tonal-primary btn-sm"
						title="Sign in with the write password to change bookmarks"
					>
						Sign in to edit
					</a>
				{/if}
				{#if mounted}
					{#if !linkzData.upgradeRequired}<BookmarkletDialog />{/if}
					<AppearanceControls />
					{#if linkzData.write}
						<!-- Settings hold the passwords, so only writers see them. -->
						<SettingsDialog />
					{/if}
				{/if}
			</AppBar.Trail>
		</AppBar.Toolbar>
	</AppBar>

	<!-- A little darker than the page in every theme, so the selected folder and
     the cards stand out. -->
	<!-- max-md:ps-10 keeps the cards clear of the drawer's tab on the left edge. -->
	<main class="flex-1 bg-black/5 px-4 py-6 dark:bg-black/25 {folders.length ? 'max-md:ps-10' : ''}">
		{#if linkzData.upgradeRequired}
			<div class="mb-4 card preset-tonal-warning p-4" role="alert">
				This bookmark file is read-only.
				{#if localAccess?.installation}
					Upgrade the Linkz server to make changes.
					<button class="btn preset-tonal btn-sm" onclick={() => (updatesOpen = true)}>
						Check for updates
					</button>
				{:else}
					To make changes, log in to the server running Linkz and upgrade Linkz there.
				{/if}
			</div>
		{/if}
		{#if linkzData.error}
			<div class="card preset-tonal-error p-4" role="alert">
				<p class="font-semibold">Could not load bookmarks</p>
				<p class="text-sm">{linkzData.error}</p>
			</div>
		{:else if !file}
			<div class="link-grid" aria-busy="true" aria-label="Loading bookmarks">
				{#each Array(6) as _, i (i)}
					<div class="h-24 placeholder animate-pulse rounded-container"></div>
				{/each}
			</div>
		{:else if folders.length === 0}
			<SearchField />
			<div class={panel}>
				<!-- In line with the first title (Pinned, or the page's own). -->
				{#if shown.length}<div class="absolute top-3 right-3"><SortToggle /></div>{/if}
				{#if !pinnedView}<PinnedSection {pinned} />{/if}
				{@render children()}
			</div>
		{:else}
			<div class="grid gap-6 md:grid-cols-[16rem_1fr] lg:grid-cols-[18rem_1fr]">
				<aside
					class="hidden self-start md:sticky md:top-20 md:block md:max-h-[calc(100vh-6rem)] md:overflow-y-auto {panel}"
					aria-label="Folders"
				>
					{@render sidebar()}
				</aside>
				<!-- Below md the sidebar slides out from a tab on the left edge. -->
				<FolderDrawer>{@render sidebar()}</FolderDrawer>
				<div class="min-w-0">
					<SearchField />
					<div class={panel}>
						<!-- In line with the first title (Pinned, or the page's own). -->
						{#if shown.length}<div class="absolute top-3 right-3"><SortToggle /></div>{/if}
						{#if !pinnedView}<PinnedSection {pinned} />{/if}
						{@render children()}
					</div>
				</div>
			</div>
		{/if}
	</main>
</div>

<EditDialog />
<ExpiredPrompt />

<Toast.Group {toaster}>
	{#snippet children(toast)}
		<Toast
			{toast}
			class="flex w-96 max-w-[calc(100vw-2rem)] items-start gap-3 card preset-filled-warning-500 p-4 shadow-xl"
		>
			<Toast.Message class="min-w-0 flex-1">
				<Toast.Title class="font-semibold">{toast.title}</Toast.Title>
				<Toast.Description class="text-sm break-words">{toast.description}</Toast.Description>
			</Toast.Message>
			<Toast.CloseTrigger class="btn-icon size-6 shrink-0 hover:preset-tonal" aria-label="Close" />
		</Toast>
	{/snippet}
</Toast.Group>
