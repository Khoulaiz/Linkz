<script lang="ts">
	import { search } from '#lib/data.svelte.ts';
	import { usedTags, type Bookmark } from '#lib/linkz.ts';

	let { bookmarks }: { bookmarks: Bookmark[] } = $props();

	const tags = $derived(usedTags(bookmarks));
</script>

<!-- A table of contents of the tags: one per line, counts on the right like the folder tree. -->
{#if tags.length}
	<section class="mt-6" aria-labelledby="tag-list-label">
		<h2 id="tag-list-label" class="mb-1 text-xs tracking-wide text-surface-600-400 uppercase">
			# Tags
		</h2>
		<ul class="ps-3">
			{#each tags as [tag, count] (tag)}
				{@const active = search.query === `#${tag}`}
				<li>
					<button
						type="button"
						class="flex w-full items-center gap-2 rounded-base px-2 py-1 text-start text-sm transition hover:preset-tonal {active
							? 'preset-tonal-primary'
							: ''}"
						title="Search for #{tag}"
						aria-pressed={active}
						onclick={() => search.setTag(tag)}
					>
						<span class="min-w-0 flex-1 truncate">#{tag}</span>
						<span class="badge preset-tonal-surface text-xs" title="{count} bookmarks">
							{count}
						</span>
					</button>
				</li>
			{/each}
		</ul>
	</section>
{/if}
