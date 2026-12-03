<script lang="ts">
	import { search } from '#lib/data.svelte.ts';
	import { highlight } from '#lib/linkz.ts';

	// tag is set for a tag, which only tag terms (#word) highlight.
	let { text, tag = false }: { text: string; tag?: boolean } = $props();
</script>

{#each highlight(text, search.terms, tag) as part, i (i)}{#if part.match}<mark
			class="rounded-xs bg-warning-300 text-surface-950"
		>
			{part.text}
		</mark>{:else}{part.text}{/if}{/each}
