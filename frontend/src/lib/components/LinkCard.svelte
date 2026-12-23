<script lang="ts">
	import Icon from '@iconify/svelte';
	import hourglassIcon from '@iconify-icons/lucide/hourglass';
	import pencilIcon from '@iconify-icons/lucide/pencil';
	import pinIcon from '@iconify-icons/lucide/pin';
	import { drag, editing as editDialog, linkzData, search } from '#lib/data.svelte.ts';
	import {
		daysUntil,
		hostname,
		isPinned,
		localDay,
		pinBookmark,
		saveTag,
		siteOf,
		type Bookmark
	} from '#lib/linkz.ts';
	import Favicon from './Favicon.svelte';
	import Highlight from './Highlight.svelte';
	import TagAdder from './TagAdder.svelte';

	let { bookmark }: { bookmark: Bookmark } = $props();

	let saveError = $state('');

	async function save(tag: string) {
		if (!bookmark.guid) return;
		saveError = '';
		try {
			bookmark.tags = await saveTag(bookmark.guid, tag);
		} catch (e) {
			saveError = `Could not save #${tag}: ${e instanceof Error ? e.message : String(e)}`;
		}
	}

	async function togglePin() {
		if (!bookmark.guid) return;
		saveError = '';
		try {
			linkzData.file = await pinBookmark(bookmark.guid, !pinned);
		} catch (e) {
			saveError = `Could not save the pin: ${e instanceof Error ? e.message : String(e)}`;
		}
	}

	// Cards can be dragged onto a folder in the tree; the URL goes along, so
	// dropping on another app still works.
	function ondragstart(e: DragEvent & { currentTarget: HTMLElement }) {
		if (!bookmark.guid || !e.dataTransfer) return;
		const rect = e.currentTarget.getBoundingClientRect();
		e.dataTransfer.setDragImage(e.currentTarget, e.clientX - rect.left, e.clientY - rect.top);
		e.dataTransfer.setData('text/uri-list', url);
		e.dataTransfer.setData('text/plain', url);
		e.dataTransfer.effectAllowed = 'all';
		drag.guid = bookmark.guid;
	}

	const url = $derived(bookmark.url ?? '');
	const pinned = $derived(isPinned(bookmark));
	const host = $derived(hostname(url));
	const site = $derived(siteOf(url));
	// While searching, show the whole URL so matches outside the host are visible.
	/** tagMatches reports whether a #word search term is found in tag. */
	const tagMatches = (tag: string) => search.terms.some((t) => t.tag && tag.search(t.re) >= 0);
	const shownUrl = $derived(search.terms.length ? url.replace(/^https?:\/\//, '') : host);
</script>

<article
	class="relative isolate flex flex-col gap-2 card preset-outlined-surface-200-800 bg-surface-50-950 p-4 transition hover:preset-tonal-primary {drag.guid &&
	drag.guid === bookmark.guid
		? 'scale-95 opacity-40'
		: ''}"
	draggable={bookmark.guid && linkzData.write ? 'true' : undefined}
	{ondragstart}
	ondragend={() => (drag.guid = undefined)}
>
	<!-- Behind the text and out of the layout, so nothing moves when it loads.
	     Most icons have 32 pixels; larger than this they look blurry. -->
	{#key site}
		{#if site}
			<Favicon {url} {site} class="absolute inset-0 -z-10 m-auto size-12 opacity-50" />
		{/if}
	{/key}
	<a
		href={url}
		target="_blank"
		rel="noopener noreferrer"
		class="flex flex-col gap-0.5 after:absolute after:inset-0 after:rounded-container"
		title={url}
	>
		<!-- pe-6 keeps the title clear of the pin. -->
		<span class="leading-snug font-semibold break-words {linkzData.write || pinned ? 'pe-6' : ''}">
			<Highlight text={bookmark.title || host} />
		</span>
		<span class="flex items-center gap-1 text-xs">
			<span class="min-w-0 break-all {search.terms.length ? '' : 'truncate'}">
				<Highlight text={shownUrl} />
			</span>
			{#if bookmark.expireDate}
				{@const expires = `${daysUntil(bookmark.expireDate) < 0 ? 'Expired' : 'Expires'} on ${localDay(bookmark.expireDate)}`}
				<!-- As wide as the pin and edit buttons, to be in line with them.
				     relative z-10: above the link's cover, so its own title shows. -->
				<span
					class="relative z-10 -my-1 ms-auto flex w-6 shrink-0 justify-center text-warning-700-300"
					title={expires}
				>
					<Icon icon={hourglassIcon} class="size-4.5" aria-hidden="true" />
					<span class="sr-only">{expires}</span>
				</span>
			{/if}
		</span>
	</a>
	{#if bookmark.guid && linkzData.write}
		<!-- z-10: above the link that covers the whole card. -->
		<button
			type="button"
			class="absolute top-3 right-4 z-10 btn-icon size-6 rounded-base hover:preset-tonal {pinned
				? 'text-primary-600-400'
				: 'text-surface-600-400'}"
			title={pinned ? 'Unpin' : 'Pin'}
			aria-label="Pin {bookmark.title || host}"
			aria-pressed={pinned}
			onclick={togglePin}
		>
			<Icon
				icon={pinIcon}
				class="size-4.5 shrink-0 {pinned ? '[&_path]:fill-current' : ''}"
				aria-hidden="true"
			/>
		</button>
	{:else if pinned}
		<span
			class="absolute top-3 right-4 flex size-6 items-center justify-center text-primary-600-400"
			title="Pinned"
		>
			<Icon icon={pinIcon} class="size-4.5 [&_path]:fill-current" aria-label="Pinned" />
		</span>
	{/if}
	{#if bookmark.notes}
		<p class="text-sm whitespace-pre-line text-surface-700 dark:text-surface-200">
			<Highlight text={bookmark.notes} />
		</p>
	{/if}
	{#if bookmark.tags?.length || bookmark.guid}
		<!-- z-10: above the link that covers the whole card. -->
		<ul class="relative z-10 mt-auto flex flex-wrap items-center gap-1 pt-1" aria-label="Tags">
			{#each bookmark.tags ?? [] as tag (tag)}
				<li class="flex items-center">
					<button
						type="button"
						class="badge h-6 text-xs hover:preset-filled-secondary-500 {tagMatches(tag)
							? 'bg-warning-300 text-surface-950'
							: 'preset-tonal-secondary'}"
						title="Search for #{tag}"
						onclick={() => search.addTag(tag)}
					>
						<!-- A matching tag is marked as a whole, in the color of matched text. -->
						<span>#{tag}</span>
					</button>
				</li>
			{/each}
			{#if bookmark.guid && linkzData.write}
				<li class="flex items-center">
					<TagAdder tags={bookmark.tags ?? []} onadd={save} />
				</li>
				<li class="ms-auto flex items-center">
					<button
						type="button"
						class="btn-icon size-6 rounded-base text-surface-600-400 hover:preset-tonal"
						title="Edit {bookmark.title || host}"
						aria-label="Edit {bookmark.title || host}"
						onclick={(e) => editDialog.open(bookmark, e.currentTarget)}
					>
						<Icon icon={pencilIcon} class="size-4.5 shrink-0" aria-hidden="true" />
					</button>
				</li>
			{/if}
		</ul>
		{#if saveError}
			<p class="relative z-10 text-xs text-error-600-400" role="alert">{saveError}</p>
		{/if}
	{/if}
</article>
