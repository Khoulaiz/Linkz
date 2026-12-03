<script lang="ts">
	import { hostname, type Bookmark } from '#lib/linkz.ts';

	let { bookmark }: { bookmark: Bookmark } = $props();

	const url = $derived(bookmark.url ?? '');
	const host = $derived(hostname(url));
</script>

<article
	class="relative flex flex-col gap-2 card preset-outlined-surface-200-800 bg-surface-50-950 p-4 transition-colors hover:preset-tonal-primary"
>
	<a
		href={url}
		target="_blank"
		rel="noopener noreferrer"
		class="flex flex-col gap-0.5 after:absolute after:inset-0 after:rounded-container"
		title={url}
	>
		<span class="leading-snug font-semibold break-words">{bookmark.title || host}</span>
		<span class="truncate text-xs text-surface-600-400">{host}</span>
	</a>
	{#if bookmark.notes}
		<p class="text-sm whitespace-pre-line text-surface-700-300">{bookmark.notes}</p>
	{/if}
	{#if bookmark.tags?.length}
		<ul class="mt-auto flex flex-wrap gap-1 pt-1" aria-label="Tags">
			{#each bookmark.tags as tag (tag)}
				<li class="badge preset-tonal-secondary text-xs">{tag}</li>
			{/each}
		</ul>
	{/if}
</article>
