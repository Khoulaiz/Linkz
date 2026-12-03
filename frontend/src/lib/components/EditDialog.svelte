<script lang="ts">
	import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
	import { editing, linkzData } from '#lib/data.svelte.ts';
	import { editBookmark, isFolder } from '#lib/linkz.ts';

	// The one dialog for editing a folder (title, notes) or a bookmark (also
	// its URL); open while editing.bookmark is set.
	const bookmark = $derived(editing.bookmark);
	const folder = $derived(bookmark ? isFolder(bookmark) : false);

	let title = $state('');
	let url = $state('');
	let notes = $state('');
	let saving = $state(false);
	let error = $state('');
	let titleInput = $state<HTMLInputElement>();

	// Start from the bookmark's current text each time the dialog opens.
	$effect.pre(() => {
		if (!bookmark) return;
		title = bookmark.title ?? '';
		url = bookmark.url ?? '';
		notes = bookmark.notes ?? '';
		error = '';
		saving = false;
	});

	function close() {
		editing.bookmark = undefined;
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!bookmark?.guid || saving) return;
		saving = true;
		error = '';
		try {
			linkzData.file = await editBookmark(
				bookmark.guid,
				folder ? { title, notes } : { title, notes, url }
			);
			close();
		} catch (err) {
			error = `Could not save: ${err instanceof Error ? err.message : String(err)}`;
		} finally {
			saving = false;
		}
	}
</script>

<Dialog
	open={bookmark !== undefined}
	onOpenChange={(e) => {
		if (!e.open) close();
	}}
	initialFocusEl={() => titleInput ?? null}
	finalFocusEl={() => editing.returnFocus ?? null}
>
	<Portal>
		<Dialog.Backdrop class="fixed inset-0 z-50 bg-surface-950/50" />
		<Dialog.Positioner class="fixed inset-0 z-50 flex items-center justify-center p-4">
			<Dialog.Content class="w-full max-w-lg card bg-surface-100-900 p-6 shadow-xl">
				<form class="space-y-4" onsubmit={save}>
					<Dialog.Title class="h4">{folder ? 'Edit folder' : 'Edit bookmark'}</Dialog.Title>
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
					{#if !folder}
						<label class="label">
							<span class="label-text">URL</span>
							<input
								class="input"
								type="url"
								bind:value={url}
								required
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
