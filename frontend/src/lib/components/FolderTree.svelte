<script lang="ts">
	import { TreeView, createTreeViewCollection } from '@skeletonlabs/skeleton-svelte';
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import Icon from '@iconify/svelte';
	import pencilIcon from '@iconify-icons/lucide/pencil';
	import { drag, linkzData, moveTo } from '#lib/data.svelte.ts';
	import FolderEditDialog from './FolderEditDialog.svelte';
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

	/** editing is the folder whose title and notes are being edited. */
	let editing = $state<FolderNode>();
	/** editButton opened the dialog and gets the focus back. */
	let editButton = $state<HTMLElement>();

	// Drag and drop: cards (see LinkCard) are dropped on a folder, or on
	// "All bookmarks" (folder "") to move them to the top level.
	/** over is the folder the card is dragged over. */
	let over = $state<string>();
	/** result flashes on the folder a card was dropped on. */
	let result = $state<{ folder: string; ok: boolean }>();
	let moveError = $state('');
	let resultTimer: ReturnType<typeof setTimeout> | undefined;

	function dropTarget(folder: string) {
		return {
			ondragenter: (e: DragEvent) => {
				if (!drag.guid) return;
				e.preventDefault();
				over = folder;
			},
			ondragover: (e: DragEvent) => {
				if (!drag.guid) return;
				e.preventDefault(); // allows the drop
				if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
				over = folder;
			},
			ondragleave: (e: DragEvent & { currentTarget: EventTarget & HTMLElement }) => {
				// Moving onto a child element also fires dragleave.
				if (!e.currentTarget.contains(e.relatedTarget as Node | null) && over === folder) {
					over = undefined;
				}
			},
			ondrop: async (e: DragEvent) => {
				const guid = drag.guid;
				if (!guid) return;
				e.preventDefault();
				over = undefined;
				drag.guid = undefined;
				moveError = '';
				let ok = true;
				try {
					await moveTo(guid, folder);
				} catch (err) {
					ok = false;
					moveError = `Could not move the bookmark: ${err instanceof Error ? err.message : String(err)}`;
				}
				clearTimeout(resultTimer);
				result = { folder, ok };
				resultTimer = setTimeout(() => (result = undefined), 1200);
			}
		};
	}

	/**
	 * rowClass marks the selected folder like "All bookmarks": softer than the
	 * tree's own inverted colors, which it overrides. The drop styles win.
	 */
	function rowClass(folder: string): string {
		const drop = dropClass(folder);
		if (drop.includes('preset-filled')) return drop;
		return `${folder === selected ? 'preset-tonal-primary' : ''} ${drop}`;
	}

	/** dropClass styles folder as a drop target while a card is dragged, and after the drop. */
	function dropClass(folder: string): string {
		if (result?.folder === folder) {
			return result.ok
				? 'preset-filled-success-500 ring-2 ring-success-500'
				: 'preset-filled-error-500 ring-2 ring-error-500';
		}
		if (!drag.guid) return '';
		if (over === folder) return 'preset-filled-primary-500 ring-2 ring-primary-500 scale-[1.02]';
		return 'outline-2 outline-dashed -outline-offset-2 outline-primary-500/50';
	}
</script>

<!-- Rows span the whole tree and end with the same pe-2 as "All bookmarks",
     so all counts line up on the right. -->
{#snippet label(node: FolderNode)}
	<span class="flex min-w-0 flex-1 flex-col">
		<span class="flex items-center gap-2">
			<span class="truncate font-semibold">{node.title}</span>
			<!-- Stop the events, or the tree would open the folder or handle the keys. -->
			{#if linkzData.write}
				<button
					type="button"
					class="btn-icon size-6 shrink-0 rounded-base text-surface-600-400 hover:preset-tonal"
					title="Edit {node.title}"
					aria-label="Edit {node.title}"
					onclick={(e) => {
						e.stopPropagation();
						editButton = e.currentTarget;
						editing = node;
					}}
					onkeydown={(e) => e.stopPropagation()}
				>
					<Icon icon={pencilIcon} class="size-3.5" aria-hidden="true" />
				</button>
			{/if}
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
				<TreeView.BranchControl
					class="w-full items-start rounded-base pe-2 transition {rowClass(node.id)}"
					{...dropTarget(node.id)}
				>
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
			<TreeView.Item
				class="w-full rounded-base pe-2 transition {rowClass(node.id)}"
				{...dropTarget(node.id)}
			>
				{@render label(node)}
			</TreeView.Item>
		{/if}
	</TreeView.NodeProvider>
{/snippet}

<nav aria-label="Folders">
	<a
		href={resolve('/')}
		class="mb-2 flex items-center gap-2 rounded-base px-2 py-1.5 font-semibold transition hover:preset-tonal {selected
			? ''
			: 'preset-tonal-primary'} {dropClass('')}"
		aria-current={selected ? undefined : 'page'}
		{...dropTarget('')}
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
		<TreeView.Tree class="w-full">
			{#each folders as node, i (node.id)}
				{@render treeNode(node, [i])}
			{/each}
		</TreeView.Tree>
	</TreeView>
	<!-- Messages go below the tree: above it they would push the drop targets away from the cursor. -->
	{#if drag.guid}
		<p class="mt-3 text-xs text-primary-700-300" aria-live="polite">
			Drop on a folder to move the bookmark there, or on All bookmarks to move it to the top.
		</p>
	{/if}
	{#if moveError}
		<p class="mt-3 card preset-tonal-error p-2 text-xs" role="alert">{moveError}</p>
	{/if}
</nav>

<FolderEditDialog folder={editing} returnFocus={editButton} onclose={() => (editing = undefined)} />
