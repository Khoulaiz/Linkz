<script lang="ts">
	import { TreeView, createTreeViewCollection } from '@skeletonlabs/skeleton-svelte';
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import type { FolderNode } from '#lib/linkz.ts';

	let {
		folders,
		selected,
		total
	}: {
		folders: FolderNode[];
		/** selected is the id of the shown folder; undefined shows all bookmarks. */
		selected?: string;
		/** total is the number of links in the whole file. */
		total: number;
	} = $props();

	const collection = $derived(
		createTreeViewCollection<FolderNode>({
			rootNode: { id: 'root', title: '', count: 0, children: folders },
			nodeToValue: (n) => n.id,
			nodeToString: (n) => n.title
		})
	);

	// All folders start expanded. Expanding is only done by the arrow (or the
	// keyboard), so a click on a folder navigates without collapsing it.
	let expanded = $state<string[]>(untrack(() => collection.getBranchValues()));

	function toggle(id: string) {
		expanded = expanded.includes(id) ? expanded.filter((e) => e !== id) : [...expanded, id];
	}

	function open(id: string | undefined) {
		if (id && id !== selected) goto(resolve('/[...id]', { id }));
	}
</script>

{#snippet label(node: FolderNode)}
	<span class="flex min-w-0 flex-1 flex-col">
		<span class="flex items-center gap-2">
			<span class="truncate font-semibold">{node.title}</span>
			<span class="ml-auto badge preset-tonal-surface text-xs" title="{node.count} bookmarks">
				{node.count}
			</span>
		</span>
		{#if node.notes}
			<span class="line-clamp-2 text-xs text-surface-600-400">{node.notes}</span>
		{/if}
	</span>
{/snippet}

{#snippet treeNode(node: FolderNode, indexPath: number[])}
	<TreeView.NodeProvider value={{ node, indexPath }}>
		{#if node.children}
			<TreeView.Branch>
				<TreeView.BranchControl class="items-start">
					<TreeView.BranchIndicator
						class="mt-0.5 cursor-pointer"
						onclick={(e: MouseEvent) => {
							e.stopPropagation();
							toggle(node.id);
						}}
					/>
					<TreeView.BranchText class="min-w-0 flex-1">{@render label(node)}</TreeView.BranchText>
				</TreeView.BranchControl>
				<TreeView.BranchContent>
					<TreeView.BranchIndentGuide />
					{#each node.children as child, i (child.id)}
						{@render treeNode(child, [...indexPath, i])}
					{/each}
				</TreeView.BranchContent>
			</TreeView.Branch>
		{:else}
			<TreeView.Item>{@render label(node)}</TreeView.Item>
		{/if}
	</TreeView.NodeProvider>
{/snippet}

<nav aria-label="Folders">
	<a
		href={resolve('/')}
		class="mb-2 flex items-center gap-2 rounded-base px-2 py-1.5 font-semibold hover:preset-tonal {selected
			? ''
			: 'preset-tonal-primary'}"
		aria-current={selected ? undefined : 'page'}
	>
		All bookmarks
		<span class="ml-auto badge preset-tonal-surface text-xs">{total}</span>
	</a>

	<TreeView
		{collection}
		expandedValue={expanded}
		onExpandedChange={(e) => (expanded = e.expandedValue)}
		expandOnClick={false}
		selectedValue={selected ? [selected] : []}
		onSelectionChange={(e) => open(e.selectedValue[0])}
	>
		<TreeView.Label class="text-xs tracking-wide text-surface-600-400 uppercase">
			Folders
		</TreeView.Label>
		<TreeView.Tree>
			{#each folders as node, i (node.id)}
				{@render treeNode(node, [i])}
			{/each}
		</TreeView.Tree>
	</TreeView>
</nav>
