<script lang="ts">
	import { search } from '#lib/data.svelte.ts';
	import { hostname, type Bookmark } from '#lib/linkz.ts';
	import Highlight from './Highlight.svelte';

	let { bookmark }: { bookmark: Bookmark } = $props();

	const url = $derived(bookmark.url ?? '');
	const host = $derived(hostname(url));
	// While searching, show the whole URL so matches outside the host are visible.
	const shownUrl = $derived(search.terms.length ? url.replace(/^https?:\/\//, '') : host);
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
		<span class="leading-snug font-semibold break-words">
			<Highlight text={bookmark.title || host} />
		</span>
		<span class="text-xs break-all text-surface-600-400 {search.terms.length ? '' : 'truncate'}">
			<Highlight text={shownUrl} />
		</span>
	</a>
	{#if bookmark.notes}
		<p class="text-sm whitespace-pre-line text-surface-700-300">
			<Highlight text={bookmark.notes} />
		</p>
	{/if}
	{#if bookmark.tags?.length}
		<!-- z-10: above the link that covers the whole card. -->
		<ul class="relative z-10 mt-auto flex flex-wrap gap-1 pt-1" aria-label="Tags">
			{#each bookmark.tags as tag (tag)}
				<li>
					<button
						type="button"
						class="badge preset-tonal-secondary text-xs hover:preset-filled-secondary-500"
						title="Search for #{tag}"
						onclick={() => search.addTag(tag)}
					>
						<span>#<Highlight text={tag} tag /></span>
					</button>
				</li>
			{/each}
		</ul>
	{/if}
</article>
