<script lang="ts">
	import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
	import { linkzData } from '#lib/data.svelte.ts';
	import { editBookmark, findFolder, type FolderNode } from '#lib/linkz.ts';

	let {
		folder,
		returnFocus,
		onclose
	}: {
		/** folder is the folder being edited; the dialog is open while it is set. */
		folder: FolderNode | undefined;
		/** returnFocus gets the focus back when the dialog closes. */
		returnFocus?: HTMLElement;
		onclose: () => void;
	} = $props();

	let title = $state('');
	let notes = $state('');
	let saving = $state(false);
	let error = $state('');
	let titleInput = $state<HTMLInputElement>();

	// Start from the folder's current text each time the dialog opens.
	$effect.pre(() => {
		if (!folder) return;
		// The bookmark itself: the tree shows a placeholder for a missing title.
		const b = findFolder(linkzData.file?.bookmarks ?? [], folder.id);
		title = b?.title ?? '';
		notes = b?.notes ?? '';
		error = '';
		saving = false;
	});

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!folder || saving) return;
		saving = true;
		error = '';
		try {
			linkzData.file = await editBookmark(folder.id, title, notes);
			onclose();
		} catch (err) {
			error = `Could not save: ${err instanceof Error ? err.message : String(err)}`;
		} finally {
			saving = false;
		}
	}
</script>

<Dialog
	open={folder !== undefined}
	onOpenChange={(e) => {
		if (!e.open) onclose();
	}}
	initialFocusEl={() => titleInput ?? null}
	finalFocusEl={() => returnFocus ?? null}
>
	<Portal>
		<Dialog.Backdrop class="fixed inset-0 z-50 bg-surface-950/50" />
		<Dialog.Positioner class="fixed inset-0 z-50 flex items-center justify-center p-4">
			<Dialog.Content class="w-full max-w-lg card bg-surface-100-900 p-6 shadow-xl">
				<form class="space-y-4" onsubmit={save}>
					<Dialog.Title class="h4">Edit folder</Dialog.Title>
					<label class="label">
						<span class="label-text">Title</span>
						<input
							class="input"
							type="text"
							bind:value={title}
							bind:this={titleInput}
							onfocus={(e) => e.currentTarget.select()}
							placeholder="Untitled folder"
							autocomplete="off"
						/>
					</label>
					<label class="label">
						<span class="label-text">Notes</span>
						<textarea
							class="textarea"
							rows="4"
							bind:value={notes}
							placeholder="What is in this folder?"></textarea>
					</label>
					{#if error}
						<p class="card preset-tonal-error p-2 text-sm" role="alert">{error}</p>
					{/if}
					<footer class="flex justify-end gap-2">
						<Dialog.CloseTrigger type="button" class="btn preset-tonal">Cancel</Dialog.CloseTrigger>
						<button type="submit" class="btn preset-filled-primary-500" disabled={saving}>
							{saving ? 'Saving…' : 'Save'}
						</button>
					</footer>
				</form>
			</Dialog.Content>
		</Dialog.Positioner>
	</Portal>
</Dialog>
