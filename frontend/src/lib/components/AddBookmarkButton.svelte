<script lang="ts">
	import Icon from '@iconify/svelte';
	import bookmarkPlusIcon from '@iconify-icons/lucide/bookmark-plus';
	import { drag, editing, linkzData } from '#lib/data.svelte.ts';
	import { droppedLink } from '#lib/linkz.ts';

	let {
		parent,
		name
	}: {
		/** parent is the GUID of the folder that gets the new bookmark. */
		parent: string;
		/** name is the folder's title, for the label. */
		name: string;
	} = $props();

	/** over is set while a link from outside is dragged over the button. */
	let over = $state(false);
	let rejected = $state(false);

	// A link dragged from another tab or app can be dropped here. Cards of
	// this page (drag.guid) are moved in the folder tree instead.
	function carriesLink(e: DragEvent): boolean {
		const types = e.dataTransfer?.types ?? [];
		return !drag.guid && (types.includes('text/uri-list') || types.includes('text/plain'));
	}

	function ondragover(e: DragEvent) {
		if (!carriesLink(e)) return;
		e.preventDefault(); // allows the drop
		if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy';
		over = true;
	}

	function ondrop(e: DragEvent & { currentTarget: HTMLButtonElement }) {
		if (!carriesLink(e) || !e.dataTransfer) return;
		e.preventDefault();
		over = false;
		const link = droppedLink(e.dataTransfer);
		if (!link) {
			// Plain text that is no web address; the drop could not tell before.
			rejected = true;
			setTimeout(() => (rejected = false), 1200);
			return;
		}
		editing.create(parent, e.currentTarget, 'link', link);
	}
</script>

{#if linkzData.write}
	<!-- Children ignore the pointer, so moving over them fires no dragleave. -->
	<button
		type="button"
		class="btn h-13 w-full shrink-0 justify-start gap-3 rounded-full border-2 px-5 text-start transition lg:w-56 [&>*]:pointer-events-none {rejected
			? 'border-error-500 preset-tonal-error'
			: over
				? 'scale-105 border-success-500 preset-tonal-success ring-4 ring-success-500/30'
				: 'border-primary-500 text-primary-700-300 hover:preset-tonal-primary'}"
		title="Add a bookmark to {name}, or drop a link here"
		aria-label="Add bookmark to {name}"
		onclick={(e) => editing.create(parent, e.currentTarget, 'link')}
		ondragenter={ondragover}
		{ondragover}
		ondragleave={() => (over = false)}
		{ondrop}
	>
		<Icon icon={bookmarkPlusIcon} class="size-5 shrink-0" aria-hidden="true" />
		<span class="flex flex-col leading-tight">
			<span class="font-semibold">
				{rejected ? 'Not a link' : over ? 'Drop to add' : 'Add bookmark'}
			</span>
			<span class="text-xs opacity-80">
				{rejected ? 'only web addresses' : over ? 'opens the new bookmark' : 'or drop a link here'}
			</span>
		</span>
	</button>
{/if}
