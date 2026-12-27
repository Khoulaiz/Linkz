<script lang="ts">
	import { Dialog, Menu, Portal } from '@skeletonlabs/skeleton-svelte';
	import { untrack } from 'svelte';
	import Icon from '@iconify/svelte';
	import xIcon from '@iconify-icons/lucide/x';
	import chevronDownIcon from '@iconify-icons/lucide/chevron-down';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { editing, linkzData } from '#lib/data.svelte.ts';
	import {
		addFolder,
		addLink,
		countBookmarks,
		defaultExpireDate,
		deleteBookmark,
		editBookmark,
		findBookmark,
		findFolder,
		folderPaths,
		isFolder,
		maxExpireDays,
		moveBookmark,
		parentGuid,
		type Bookmark,
		type LinkzFile
	} from '#lib/linkz.ts';
	import ExpireField from './ExpireField.svelte';
	import TagAdder from './TagAdder.svelte';

	// The one dialog for editing a folder (title, notes) or a bookmark (also
	// its URL), for deleting either, and for creating one in editing.parent.
	const bookmark = $derived(editing.bookmark);
	const creating = $derived(editing.parent !== undefined);
	const open = $derived(bookmark !== undefined || creating);
	// The bookmark in the file: a card may show a copy of a folder that has a
	// URL of its own, without the folder's contents.
	const real = $derived(
		bookmark?.guid ? findBookmark(linkzData.file?.bookmarks ?? [], bookmark.guid) : undefined
	);
	const folder = $derived(creating ? editing.kind === 'folder' : isFolder(real ?? bookmark ?? {}));
	const showUrl = $derived(!folder || !!real?.url);
	/** contents counts what deleting the folder deletes with it. */
	const contents = $derived(
		folder && real?.children ? countBookmarks(real.children) : { links: 0, folders: 0 }
	);

	let title = $state('');
	let url = $state('');
	let notes = $state('');
	let tags = $state<string[]>([]);
	let expireDate = $state('');
	/** defaultDays is a folder's defaultExpireDays, null for none (an empty number field). */
	let defaultDays = $state<number | null>(null);
	/** location is the GUID of the folder the bookmark goes into, "" for the top level. */
	let location = $state('');
	/** from is the folder the bookmark is in now; undefined while creating. */
	let from = $state<string>();
	const folders = $derived(folderPaths(linkzData.file?.bookmarks ?? []));
	const topLevel = 'All bookmarks (top level)';
	const locationName = $derived(folders.find((f) => f.guid === location)?.path ?? topLevel);
	let busy = $state(false);
	let error = $state('');
	/** confirming asks before deleting a folder that is not empty. */
	let confirming = $state(false);
	let titleInput = $state<HTMLInputElement>();
	let savedBeforeMove: Bookmark | undefined;

	// Start from the bookmark's current text each time the dialog opens.
	$effect.pre(() => {
		if (!open) return;
		savedBeforeMove = undefined;
		title = bookmark?.title ?? editing.draft?.title ?? '';
		url = bookmark?.url ?? editing.draft?.url ?? '';
		notes = bookmark?.notes ?? editing.draft?.notes ?? '';
		tags = [...(bookmark?.tags ?? editing.draft?.tags ?? [])];
		const parent = editing.parent;
		expireDate =
			parent === undefined ? (bookmark?.expireDate ?? '') : untrack(() => defaultDate(parent));
		defaultDays = bookmark?.defaultExpireDays ?? null;
		const guid = bookmark?.guid;
		from = guid && untrack(() => parentGuid(linkzData.file?.bookmarks ?? [], guid));
		location = editing.parent ?? from ?? '';
		error = '';
		busy = false;
		confirming = false;
	});

	/** defaultDate is when a new bookmark in the folder with guid expires by default. */
	const defaultDate = (guid: string) => defaultExpireDate(linkzData.file?.bookmarks ?? [], guid);

	function setLocation(guid: string) {
		// A new bookmark takes the default of its folder, unless the user set another expiration.
		if (creating && expireDate === defaultDate(location)) expireDate = defaultDate(guid);
		location = guid;
	}

	/** run sends a change to the server and closes the dialog once it is saved. */
	async function run(change: () => Promise<LinkzFile>) {
		if (busy) return;
		busy = true;
		error = '';
		try {
			linkzData.file = await change();
			editing.close();
		} catch (err) {
			confirming = false;
			error = `Could not save: ${err instanceof Error ? err.message : String(err)}`;
		} finally {
			busy = false;
		}
	}

	function save(e: SubmitEvent) {
		e.preventDefault();
		const parent = editing.parent;
		const defaultExpireDays = defaultDays ?? 0;
		if (parent !== undefined) {
			void run(() =>
				folder
					? addFolder(parent, { title, notes, defaultExpireDays })
					: addLink(location, { title, url, notes, tags, expireDate })
			);
		} else if (bookmark?.guid) {
			const original = savedBeforeMove ?? bookmark;
			const guid = bookmark.guid;
			// Folders keep their tags and expireDate: the dialog does not show them.
			const fields = folder
				? { title, notes, defaultExpireDays }
				: { title, notes, tags, expireDate };
			const to = location;
			void run(async () => {
				const file = await editBookmark(guid, original, showUrl ? { ...fields, url } : fields);
				if (folder || from === undefined || to === from) return file;
				linkzData.file = file; // keeps the edit if the move fails
				savedBeforeMove = findBookmark(file.bookmarks, guid);
				return moveBookmark(guid, to);
			});
		}
	}

	function remove() {
		const guid = bookmark?.guid;
		if (!guid) return;
		if (!confirming && contents.links + contents.folders > 0) {
			confirming = true;
			return;
		}
		void run(async () => {
			const file = await deleteBookmark(guid);
			// The shown folder may be gone, itself or with a folder above it.
			const shown = page.params.id;
			if (shown && !findFolder(file.bookmarks, shown)) await goto(resolve('/'));
			return file;
		});
	}

	const name = $derived(title.trim() || bookmark?.title || 'Untitled folder');
	const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`;
</script>

<Dialog
	{open}
	onOpenChange={(e) => {
		if (!e.open) editing.close();
	}}
	onEscapeKeyDown={(e) => {
		// Esc in the tag editor only cancels the new tag.
		if (e.target instanceof Element && e.target.closest('[data-tag-editor]')) e.preventDefault();
	}}
	initialFocusEl={() => titleInput ?? null}
	finalFocusEl={() => (editing.returnFocus?.isConnected ? editing.returnFocus : null)}
	role={confirming ? 'alertdialog' : 'dialog'}
>
	<Portal>
		<Dialog.Backdrop class="fixed inset-0 z-50 bg-surface-950/50" />
		<Dialog.Positioner class="fixed inset-0 z-50 flex items-center justify-center p-4">
			<Dialog.Content class="w-full max-w-lg card bg-surface-100-900 p-6 shadow-xl">
				{#if linkzData.upgradeRequired}
					<p class="mb-4 card preset-tonal-warning p-2 text-sm" role="alert">
						This file is now read-only. Copy any unsaved edits before upgrading Linkz.
					</p>
				{/if}
				{#if confirming}
					<div class="space-y-4">
						<Dialog.Title class="h4">Delete folder?</Dialog.Title>
						<p>
							Deleting “{name}” also deletes everything in it:
							<strong>{plural(contents.links, 'bookmark')}</strong>
							{#if contents.folders}
								and {plural(contents.folders, 'subfolder')}{/if}. This cannot be undone.
						</p>
						{#if error}
							<p class="card preset-tonal-error p-2 text-sm" role="alert">{error}</p>
						{/if}
						<footer class="flex justify-end gap-2">
							<button
								type="button"
								class="btn preset-tonal"
								{@attach (el) => el.focus()}
								onclick={() => (confirming = false)}
							>
								Keep folder
							</button>
							<button
								type="button"
								class="btn preset-filled-error-500"
								disabled={busy || linkzData.upgradeRequired}
								onclick={remove}
							>
								{busy ? 'Deleting…' : `Delete ${plural(contents.links, 'bookmark')}`}
							</button>
						</footer>
					</div>
				{:else}
					<form class="space-y-4" onsubmit={save}>
						<Dialog.Title class="h4">
							{creating
								? folder
									? 'New folder'
									: 'New bookmark'
								: folder
									? 'Edit folder'
									: 'Edit bookmark'}
						</Dialog.Title>
						{#if editing.notice}
							<p class="card preset-tonal-primary p-2 text-sm">{editing.notice}</p>
						{/if}
						<label class="label">
							<span class="label-text">Title</span>
							<input
								class="input"
								type="text"
								bind:value={title}
								bind:this={titleInput}
								onfocus={(e) => e.currentTarget.select()}
								placeholder={folder ? 'Untitled folder' : 'Shows the host name if empty'}
								autocomplete="off"
							/>
						</label>
						{#if showUrl}
							<label class="label">
								<span class="label-text">URL</span>
								<input
									class="input"
									type="url"
									bind:value={url}
									required={!folder}
									placeholder="https://example.com"
									autocomplete="off"
									spellcheck="false"
								/>
							</label>
						{/if}
						{#if !folder}
							<label class="label">
								<span class="label-text">Location</span>
								<!-- A menu, not a native select: its list opens right under the
								     field, at the field's width. -->
								<Menu
									onSelect={(e) => setLocation(e.value)}
									positioning={{ placement: 'bottom-start', sameWidth: true }}
								>
									<Menu.Trigger
										class="select flex items-center gap-2 ps-2.75 pe-3 text-start"
										aria-label="Location: {locationName}"
									>
										<span class="min-w-0 flex-1 truncate">{locationName}</span>
										<Icon
											icon={chevronDownIcon}
											class="size-4 shrink-0 text-surface-600-400"
											aria-hidden="true"
										/>
									</Menu.Trigger>
									<!-- z-[60]: above the dialog. -->
									<Portal>
										<Menu.Positioner class="z-[60]">
											<Menu.Content
												class="max-h-60 overflow-y-auto card bg-surface-100-900 p-1 shadow-xl"
											>
												{#each [{ guid: '', path: topLevel }, ...folders] as f (f.guid)}
													<Menu.Item
														value={f.guid}
														class="flex cursor-pointer items-center rounded-base px-2 py-1 text-sm data-highlighted:preset-tonal {f.guid ===
														location
															? 'font-semibold text-primary-700-300'
															: ''}"
													>
														<Menu.ItemText>{f.path}</Menu.ItemText>
													</Menu.Item>
												{/each}
											</Menu.Content>
										</Menu.Positioner>
									</Portal>
								</Menu>
							</label>
							<ExpireField bind:date={expireDate} />
						{:else}
							<label class="label">
								<span class="label-text">New bookmarks in this folder expire in days</span>
								<input
									class="input"
									type="number"
									min="1"
									max={maxExpireDays}
									step="1"
									placeholder="Never"
									bind:value={defaultDays}
								/>
							</label>
						{/if}
						<label class="label">
							<span class="label-text">Notes</span>
							<textarea
								class="textarea"
								rows="4"
								bind:value={notes}
								placeholder={folder ? 'What is in this folder?' : 'What is this link about?'}
							></textarea>
						</label>
						{#if !folder}
							<div class="label">
								<span class="label-text" id="edit-tags-label">Tags</span>
								<ul class="flex flex-wrap items-center gap-1" aria-labelledby="edit-tags-label">
									{#each tags as tag (tag)}
										<li class="badge h-6 gap-0.5 preset-tonal-secondary pe-0.5 text-xs">
											#{tag}
											<button
												type="button"
												class="btn-icon size-5 rounded-base hover:preset-filled-secondary-500"
												title="Remove #{tag}"
												aria-label="Remove #{tag}"
												onclick={() => (tags = tags.filter((t) => t !== tag))}
											>
												<Icon icon={xIcon} class="size-3.5 shrink-0" aria-hidden="true" />
											</button>
										</li>
									{/each}
									<li class="flex items-center">
										<TagAdder {tags} onadd={(tag) => (tags = [...tags, tag])} />
									</li>
								</ul>
							</div>
						{/if}
						{#if error}
							<p class="card preset-tonal-error p-2 text-sm" role="alert">{error}</p>
						{/if}
						<footer class="flex gap-2">
							{#if !creating}
								<button
									type="button"
									class="btn preset-filled-error-500"
									disabled={busy || linkzData.upgradeRequired}
									onclick={remove}
								>
									Delete
								</button>
							{/if}
							<Dialog.CloseTrigger type="button" class="ms-auto btn preset-tonal">
								Cancel
							</Dialog.CloseTrigger>
							<button
								type="submit"
								class="btn preset-filled-primary-500"
								disabled={busy || linkzData.upgradeRequired}
							>
								{busy ? 'Saving…' : creating ? 'Create' : 'Save'}
							</button>
						</footer>
					</form>
				{/if}
			</Dialog.Content>
		</Dialog.Positioner>
	</Portal>
</Dialog>
