<script lang="ts">
	import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { editing, linkzData } from '#lib/data.svelte.ts';
	import {
		addFolder,
		addLink,
		countBookmarks,
		deleteBookmark,
		editBookmark,
		findBookmark,
		findFolder,
		isFolder,
		type LinkzFile
	} from '#lib/linkz.ts';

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
	let busy = $state(false);
	let error = $state('');
	/** confirming asks before deleting a folder that is not empty. */
	let confirming = $state(false);
	let titleInput = $state<HTMLInputElement>();

	// Start from the bookmark's current text each time the dialog opens.
	$effect.pre(() => {
		if (!open) return;
		title = bookmark?.title ?? '';
		url = bookmark?.url ?? '';
		notes = bookmark?.notes ?? '';
		error = '';
		busy = false;
		confirming = false;
	});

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
		if (parent !== undefined) {
			void run(() =>
				folder ? addFolder(parent, { title, notes }) : addLink(parent, { title, url, notes })
			);
		} else if (bookmark?.guid) {
			const guid = bookmark.guid;
			void run(() => editBookmark(guid, showUrl ? { title, notes, url } : { title, notes }));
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
	initialFocusEl={() => titleInput ?? null}
	finalFocusEl={() => (editing.returnFocus?.isConnected ? editing.returnFocus : null)}
	role={confirming ? 'alertdialog' : 'dialog'}
>
	<Portal>
		<Dialog.Backdrop class="fixed inset-0 z-50 bg-surface-950/50" />
		<Dialog.Positioner class="fixed inset-0 z-50 flex items-center justify-center p-4">
			<Dialog.Content class="w-full max-w-lg card bg-surface-100-900 p-6 shadow-xl">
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
								disabled={busy}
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
						<label class="label">
							<span class="label-text">Notes</span>
							<textarea
								class="textarea"
								rows="4"
								bind:value={notes}
								placeholder={folder ? 'What is in this folder?' : 'What is this link about?'}
							></textarea>
						</label>
						{#if error}
							<p class="card preset-tonal-error p-2 text-sm" role="alert">{error}</p>
						{/if}
						<footer class="flex gap-2">
							{#if !creating}
								<button
									type="button"
									class="btn preset-filled-error-500"
									disabled={busy}
									onclick={remove}
								>
									Delete
								</button>
							{/if}
							<Dialog.CloseTrigger type="button" class="ms-auto btn preset-tonal">
								Cancel
							</Dialog.CloseTrigger>
							<button type="submit" class="btn preset-filled-primary-500" disabled={busy}>
								{busy ? 'Saving…' : creating ? 'Create' : 'Save'}
							</button>
						</footer>
					</form>
				{/if}
			</Dialog.Content>
		</Dialog.Positioner>
	</Portal>
</Dialog>
