<script lang="ts">
	import { search } from '#lib/data.svelte.ts';
	import { highlight } from '#lib/linkz.ts';

	// Only plain search terms mark text; tags that match a #word are marked
	// as a whole (see LinkCard).
	let { text }: { text: string } = $props();
</script>

{#each highlight(text, search.terms) as part, i (i)}{#if part.match}<mark
			class="rounded-xs bg-warning-300 text-surface-950"
		>
			{part.text}
		</mark>{:else}{part.text}{/if}{/each}
