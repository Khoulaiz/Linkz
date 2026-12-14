<script lang="ts">
	import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
	import type { Snippet } from 'svelte';
	import { afterNavigate } from '$app/navigation';
	import Icon from '@iconify/svelte';
	import panelIcon from '@iconify-icons/lucide/panel-left-open';
	import { drag, search } from '#lib/data.svelte.ts';

	// Below md the sidebar is hidden; a tab on the left edge slides it out as a
	// drawer, on a click or when a card is dragged onto the tab. It closes again
	// once a folder is opened, a tag is chosen or the dragged card is dropped.
	let { children }: { children: Snippet } = $props();

	let open = $state(false);
	/** dragged tells that a card was being dragged while the drawer was open. */
	let dragged = false;
	let closeTimer: ReturnType<typeof setTimeout> | undefined;

	afterNavigate(() => (open = false));

	$effect(() => {
		void search.query; // a tag chosen in the drawer
		open = false;
	});

	$effect(() => {
		if (!open) return;
		if (drag.guid) dragged = true;
		else if (dragged) {
			// Leaves the drop's success or error flash on the folder in view for a moment.
			dragged = false;
			clearTimeout(closeTimer);
			closeTimer = setTimeout(() => (open = false), 900);
		}
	});
</script>

<Dialog {open} onOpenChange={(e) => (open = e.open)}>
	<Dialog.Trigger
		class="fixed top-1/2 left-0 z-30 btn-icon h-14 w-8 -translate-y-1/2 rounded-s-none rounded-e-full border border-s-0 border-surface-300-700 bg-surface-100-900 shadow-md md:hidden {drag.guid
			? 'preset-filled-primary-500'
			: ''}"
		title="Folders and tags"
		aria-label="Show folders and tags"
		ondragenter={(e: DragEvent) => {
			if (!drag.guid) return;
			e.preventDefault();
			open = true;
		}}
		ondragover={(e: DragEvent) => {
			if (drag.guid) e.preventDefault();
		}}
	>
		<Icon icon={panelIcon} class="size-5" aria-hidden="true" />
	</Dialog.Trigger>
	<Portal>
		<Dialog.Backdrop class="fixed inset-0 z-50 bg-surface-950/50" />
		<Dialog.Positioner class="fixed inset-y-0 left-0 z-50 flex">
			<Dialog.Content
				class="h-dvh w-80 max-w-[85vw] overflow-y-auto bg-surface-100-900 p-3 shadow-xl transition-transform duration-200 starting:-translate-x-full"
			>
				<Dialog.Title class="sr-only">Folders and tags</Dialog.Title>
				{#if open}
					{@render children()}
				{/if}
			</Dialog.Content>
		</Dialog.Positioner>
	</Portal>
</Dialog>
