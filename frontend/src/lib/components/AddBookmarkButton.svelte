<script lang="ts">
	import Icon from '@iconify/svelte';
	import plusIcon from '@iconify-icons/lucide/plus';
	import { editing, linkzData } from '#lib/data.svelte.ts';

	let {
		parent,
		name,
		/** class sets the size (default size-8) and placement. */
		class: className = 'size-8'
	}: {
		/** parent is the GUID of the folder that gets the new bookmark. */
		parent: string;
		/** name is the folder's title, for the label. */
		name: string;
		class?: string;
	} = $props();
</script>

{#if linkzData.write}
	<button
		type="button"
		class="btn-icon shrink-0 preset-outlined-surface-400-600 text-surface-700-300 hover:preset-tonal {className}"
		title="New bookmark in {name}"
		aria-label="New bookmark in {name}"
		onclick={(e) => editing.create(parent, e.currentTarget, 'link')}
	>
		<Icon icon={plusIcon} class="size-4.5 shrink-0" aria-hidden="true" />
	</button>
{/if}
