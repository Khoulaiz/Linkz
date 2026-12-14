<script lang="ts">
	import Icon from '@iconify/svelte';
	import azIcon from '@iconify-icons/lucide/arrow-down-a-z';
	import zaIcon from '@iconify-icons/lucide/arrow-down-z-a';
	import newestIcon from '@iconify-icons/lucide/clock-arrow-down';
	import oldestIcon from '@iconify-icons/lucide/clock-arrow-up';
	import { sorting } from '#lib/data.svelte.ts';
	import type { SortMode } from '#lib/linkz.ts';

	const modes: Record<SortMode, { icon: typeof azIcon; label: string; long: string }> = {
		'title-asc': { icon: azIcon, label: 'A to Z', long: 'by title, A to Z' },
		'title-desc': { icon: zaIcon, label: 'Z to A', long: 'by title, Z to A' },
		'updated-desc': { icon: newestIcon, label: 'Newest first', long: 'newest change first' },
		'updated-asc': { icon: oldestIcon, label: 'Newest last', long: 'newest change last' }
	};
	const mode = $derived(modes[sorting.mode]);
</script>

<button
	type="button"
	class="btn preset-tonal btn-sm"
	title="Sorted {mode.long}. Click to change."
	aria-label="Sorted {mode.long}. Change the order"
	onclick={() => sorting.next()}
>
	<Icon icon={mode.icon} class="size-4 shrink-0" aria-hidden="true" />
	<span>{mode.label}</span>
</button>
