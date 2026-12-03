<script lang="ts">
	import Icon from '@iconify/svelte';
	import plusIcon from '@iconify-icons/lucide/plus';
	import pencilIcon from '@iconify-icons/lucide/pencil';
	import { tick } from 'svelte';
	import { drag, editing as editDialog, linkzData, search } from '#lib/data.svelte.ts';
	import { hostname, normalizeTag, saveTag, type Bookmark } from '#lib/linkz.ts';
	import Highlight from './Highlight.svelte';

	let { bookmark }: { bookmark: Bookmark } = $props();

	/** editing shows the inline editor for a new tag instead of the + button. */
	let editing = $state(false);
	let draft = $state('');
	let saveError = $state('');
	let addButton = $state<HTMLButtonElement>();
	const duplicate = $derived(bookmark.tags?.includes(draft) ?? false);

	function startEditing() {
		draft = '';
		saveError = '';
		editing = true;
	}

	// White space becomes "_" while typing; the caret stays where it was.
	function oninput(e: Event & { currentTarget: HTMLInputElement }) {
		const el = e.currentTarget;
		if (/\s/.test(el.value)) {
			const caret = el.selectionStart;
			el.value = normalizeTag(el.value);
			el.setSelectionRange(caret, caret);
		}
		draft = el.value;
	}

	/** finish closes the editor and saves the draft unless it is empty or a duplicate. */
	async function finish(refocus: boolean) {
		if (!editing) return; // the input fires blur when it is removed
		editing = false;
		if (refocus) {
			await tick();
			addButton?.focus();
		}
		const tag = draft;
		if (!tag || duplicate || !bookmark.guid) return;
		try {
			bookmark.tags = await saveTag(bookmark.guid, tag);
		} catch (e) {
			saveError = `Could not save #${tag}: ${e instanceof Error ? e.message : String(e)}`;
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

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'Enter' && !e.isComposing) {
			e.preventDefault();
			if (!duplicate) void finish(true);
		} else if (e.key === 'Escape') {
			// preventDefault also keeps the search field from clearing.
			e.preventDefault();
			draft = '';
			void finish(true);
		}
	}

	const url = $derived(bookmark.url ?? '');
	const host = $derived(hostname(url));
	// While searching, show the whole URL so matches outside the host are visible.
	/** tagMatches reports whether a #word search term is found in tag. */
	const tagMatches = (tag: string) => search.terms.some((t) => t.tag && tag.search(t.re) >= 0);
	const shownUrl = $derived(search.terms.length ? url.replace(/^https?:\/\//, '') : host);
</script>

<article
	class="relative flex flex-col gap-2 card preset-outlined-surface-200-800 bg-surface-50-950 p-4 transition hover:preset-tonal-primary {drag.guid &&
	drag.guid === bookmark.guid
		? 'scale-95 opacity-40'
		: ''}"
	draggable={bookmark.guid && linkzData.write ? 'true' : undefined}
	{ondragstart}
	ondragend={() => (drag.guid = undefined)}
>
	<a
		href={url}
		target="_blank"
		rel="noopener noreferrer"
		class="flex flex-col gap-0.5 after:absolute after:inset-0 after:rounded-container"
		title={url}
	>
		<!-- pe-6 keeps the title clear of the edit button. -->
		<span class="leading-snug font-semibold break-words {linkzData.write ? 'pe-6' : ''}">
			<Highlight text={bookmark.title || host} />
		</span>
		<span class="text-xs break-all text-surface-600-400 {search.terms.length ? '' : 'truncate'}">
			<Highlight text={shownUrl} />
		</span>
	</a>
	{#if bookmark.guid && linkzData.write}
		<!-- z-10: above the link that covers the whole card. -->
		<button
			type="button"
			class="absolute top-3 right-3 z-10 btn-icon size-6 rounded-base text-surface-600-400 hover:preset-tonal"
			title="Edit {bookmark.title || host}"
			aria-label="Edit {bookmark.title || host}"
			onclick={(e) => editDialog.open(bookmark, e.currentTarget)}
		>
			<Icon icon={pencilIcon} class="size-4.5 shrink-0" aria-hidden="true" />
		</button>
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
					{#if editing}
						<input
							type="text"
							class="input h-6 w-36 rounded-base px-2 text-xs {duplicate
								? 'border-error-500 ring-error-500'
								: ''}"
							placeholder="new tag"
							aria-label="New tag, Return saves, Esc cancels"
							aria-invalid={duplicate}
							aria-describedby={duplicate ? `dup-${bookmark.guid}` : undefined}
							autocomplete="off"
							spellcheck="false"
							value={draft}
							{oninput}
							{onkeydown}
							onblur={() => finish(false)}
							{@attach (el) => el.focus()}
						/>
						{#if duplicate}
							<span id="dup-{bookmark.guid}" class="ms-1 text-xs text-error-600-400">
								already tagged
							</span>
						{/if}
					{:else}
						<button
							type="button"
							class="badge h-6 px-1.5 text-xs text-secondary-700-300 hover:preset-filled-secondary-500"
							title="Add a tag"
							aria-label="Add a tag"
							onclick={startEditing}
							bind:this={addButton}
						>
							<Icon icon={plusIcon} class="size-4.5 shrink-0" aria-hidden="true" />
						</button>
					{/if}
				</li>
			{/if}
		</ul>
		{#if saveError}
			<p class="relative z-10 text-xs text-error-600-400" role="alert">{saveError}</p>
		{/if}
	{/if}
</article>
