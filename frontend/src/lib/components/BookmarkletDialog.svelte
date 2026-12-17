<script lang="ts">
	import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
	import Icon from '@iconify/svelte';
	import bookmarkPlusIcon from '@iconify-icons/lucide/bookmark-plus';
	import copyIcon from '@iconify-icons/lucide/copy';
	import checkIcon from '@iconify-icons/lucide/check';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { linkzData } from '#lib/data.svelte.ts';
	import { findFolder } from '#lib/linkz.ts';

	// A bookmarklet: a browser bookmark that, clicked on any page, opens
	// /ui/new of this Linkz (same host and port as this page) in a new tab
	// with the page's address and title filled in, and the folder shown now
	// as the location.
	const folder = $derived(
		page.params.id && linkzData.file
			? findFolder(linkzData.file.bookmarks, page.params.id)
			: undefined
	);
	const folderQuery = $derived(folder?.guid ? `&folder=${encodeURIComponent(folder.guid)}` : '');
	const folderName = $derived(folder?.guid ? folder.title || 'Untitled folder' : undefined);
	/** name is the button's text, which becomes the bookmark's name when dragged. */
	const name = $derived(folderName ? `Add to ${folderName}` : 'Add to Linkz');
	const code = $derived(
		`javascript:void(window.open('${location.origin}${resolve('/new')}?url='+encodeURIComponent(location.href)+'&title='+encodeURIComponent(document.title)+'${folderQuery}'))`
	);

	let copied = $state(false);
	let copyError = $state('');

	async function copy() {
		copyError = '';
		try {
			await navigator.clipboard.writeText(code);
			copied = true;
			setTimeout(() => (copied = false), 1500);
		} catch {
			copyError = 'Copying failed; select the text above and copy it by hand.';
		}
	}
</script>

<Dialog>
	<Dialog.Trigger class="btn preset-tonal btn-sm" title="Save pages to Linkz from any browser tab">
		<Icon icon={bookmarkPlusIcon} class="size-4 shrink-0" aria-hidden="true" />
		<span class="max-md:sr-only">Create button</span>
	</Dialog.Trigger>
	<Portal>
		<Dialog.Backdrop class="fixed inset-0 z-50 bg-surface-950/50" />
		<Dialog.Positioner class="fixed inset-0 z-50 flex items-center justify-center p-4">
			<Dialog.Content class="w-full max-w-lg space-y-4 card bg-surface-100-900 p-6 shadow-xl">
				<Dialog.Title class="h4">Save pages to Linkz from any tab</Dialog.Title>
				<Dialog.Description class="text-sm text-surface-700-300">
					This button goes into your browser's bookmarks bar. Click it on any web page, and Linkz
					opens in a new tab with a new bookmark for that page, its address and title filled in, in
					{folderName ? `the folder “${folderName}”` : 'the top level'}. If the page is saved
					already, its bookmark opens for editing. Open a folder first to make a button for that
					folder.
				</Dialog.Description>

				<div class="flex justify-center py-2">
					<!-- Clicking it here would only add Linkz itself; it is meant to be dragged. -->
					<a
						href={code}
						class="btn preset-filled-primary-500"
						title="Drag me to your bookmarks bar"
						onclick={(e) => e.preventDefault()}
					>
						<Icon icon={bookmarkPlusIcon} class="size-5 shrink-0" aria-hidden="true" />
						{name}
					</a>
				</div>

				<ol class="list-decimal space-y-1 ps-5 text-sm">
					<li>
						Show the bookmarks bar: <kbd class="kbd">Ctrl</kbd>+<kbd class="kbd">Shift</kbd>+<kbd
							class="kbd"
						>
							B
						</kbd>, or <kbd class="kbd">⌘</kbd>+<kbd class="kbd">Shift</kbd>+<kbd class="kbd">
							B
						</kbd> on a Mac (in Safari: View › Show Favorites Bar).
					</li>
					<li>Drag the <strong>{name}</strong> button above onto the bookmarks bar.</li>
					<li>On any page you want to keep, click <strong>{name}</strong> in the bar.</li>
				</ol>

				<details class="text-sm">
					<summary class="cursor-pointer text-surface-700-300">
						Dragging does not work? Create the bookmark by hand
					</summary>
					<div class="mt-2 space-y-2">
						<p>
							Add a new bookmark in your browser, name it “{name}”, and paste this as its address
							(URL):
						</p>
						<div class="flex items-start gap-2">
							<code
								class="block min-w-0 flex-1 card preset-tonal p-2 text-xs break-all whitespace-normal select-all"
							>
								{code}
							</code>
							<button
								type="button"
								class="btn-icon shrink-0 preset-tonal"
								title={copied ? 'Copied' : 'Copy'}
								aria-label={copied ? 'Copied' : 'Copy the bookmark address'}
								onclick={copy}
							>
								<Icon icon={copied ? checkIcon : copyIcon} class="size-4" aria-hidden="true" />
							</button>
						</div>
						{#if copyError}
							<p class="text-xs text-error-600-400" role="alert">{copyError}</p>
						{/if}
					</div>
				</details>

				<p class="text-xs text-surface-600-400">
					The button opens Linkz at {location.origin}, so it works while Linkz runs there.
				</p>

				<footer class="flex justify-end">
					<Dialog.CloseTrigger class="btn preset-tonal">Close</Dialog.CloseTrigger>
				</footer>
			</Dialog.Content>
		</Dialog.Positioner>
	</Portal>
</Dialog>
