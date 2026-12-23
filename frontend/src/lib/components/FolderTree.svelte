<script lang="ts">
	import { TreeView, createTreeViewCollection } from '@skeletonlabs/skeleton-svelte';
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import Icon from '@iconify/svelte';
	import pencilIcon from '@iconify-icons/lucide/pencil';
	import plusIcon from '@iconify-icons/lucide/plus';
	import pinIcon from '@iconify-icons/lucide/pin';
	import { drag, editing, linkzData, moveTo } from '#lib/data.svelte.ts';
	import { findFolder, folderExpires, type FolderNode } from '#lib/linkz.ts';
	import Hourglass from './Hourglass.svelte';

	let {
		folders,
		selected,
		pinnedView = false,
		pinned,
		total
	}: {
		folders: FolderNode[];
		/** selected is the id of the shown folder; undefined shows all bookmarks or the pinned ones. */
		selected?: string;
		/** pinnedView tells that the Pinned page is shown. */
		pinnedView?: boolean;
		/** pinned is the number of pinned bookmarks. */
		pinned: number;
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

	// Expand folders that just got their first subfolder, so a new folder shows.
	const knownBranches = new Set(untrack(() => expanded));
	$effect(() => {
		const fresh = collection.getBranchValues().filter((b) => !knownBranches.has(b));
		if (!fresh.length) return;
		for (const b of fresh) knownBranches.add(b);
		expanded = [...untrack(() => expanded), ...fresh];
	});

	function toggle(id: string) {
		expanded = expanded.includes(id) ? expanded.filter((e) => e !== id) : [...expanded, id];
	}

	// Alt+0 shows all bookmarks, Alt+1 the pinned ones, and Alt+2 to Alt+9 the
	// first eight folders as listed from top to bottom, whatever their level.
	/** shortcutFolders are the folders with a shortcut, in the order shown. */
	const shortcutFolders = $derived.by(() => {
		const shown: string[] = [];
		const walk = (nodes: FolderNode[]) => {
			for (const n of nodes) {
				if (shown.length === 8) return;
				shown.push(n.id);
				if (n.children && expanded.includes(n.id)) walk(n.children);
			}
		};
		walk(folders);
		return shown;
	});

	/** shortcut is the key that shows folder id, if it has one. */
	function shortcut(id: string): string | undefined {
		const i = shortcutFolders.indexOf(id);
		return i < 0 ? undefined : `Alt+${i + 2}`;
	}

	function onkeydown(e: KeyboardEvent) {
		// e.code, not e.key: on a Mac, Option+digit types a symbol.
		const digit = /^Digit(\d)$/.exec(e.code)?.[1];
		if (!digit || !e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
		const n = Number(digit);
		if (n === 0) goto(resolve('/'));
		else if (n === 1) goto(resolve('/pinned'));
		else if (shortcutFolders[n - 2]) open(shortcutFolders[n - 2]);
		else return;
		e.preventDefault();
	}

	function open(id: string | undefined) {
		if (id && id !== selected) goto(resolve('/[...id]', { id }));
	}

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

<!-- Buttons inside a tree row stop their events, or the tree would open the
     folder or handle the keys. -->
{#snippet addButton(parent: string, name: string)}
	<button
		type="button"
		class="relative z-10 btn-icon size-6 shrink-0 rounded-base text-surface-600-400 hover:preset-tonal"
		title="New folder in {name}"
		aria-label="New folder in {name}"
		onclick={(e) => {
			e.stopPropagation();
			e.preventDefault();
			editing.create(parent, e.currentTarget);
		}}
		onkeydown={(e) => e.stopPropagation()}
	>
		<Icon icon={plusIcon} class="size-4.5 shrink-0" aria-hidden="true" />
	</button>
{/snippet}

<!-- Rows span the whole tree and end with the same pe-2 as "All bookmarks",
     so all counts line up on the right. -->
{#snippet label(node: FolderNode)}
	<span class="flex min-w-0 flex-1 flex-col" aria-keyshortcuts={shortcut(node.id)}>
		<span class="flex items-center gap-2">
			<!-- flex-1 pushes the edit button and the count to the right end. -->
			<span class="min-w-0 flex-1 truncate font-semibold">{node.title}</span>
			{#if node.defaultExpireDays}
				<!-- -me-1.5: as close to the edit button as that is to the next one. -->
				<Hourglass text={folderExpires(node.defaultExpireDays)} class="-me-1.5" />
			{/if}
			{#if linkzData.write}
				<span class="flex shrink-0 gap-0.5">
					<button
						type="button"
						class="btn-icon size-6 shrink-0 rounded-base text-surface-600-400 hover:preset-tonal"
						title="Edit {node.title}"
						aria-label="Edit {node.title}"
						onclick={(e) => {
							e.stopPropagation();
							const folder = findFolder(linkzData.file?.bookmarks ?? [], node.id);
							if (folder) editing.open(folder, e.currentTarget);
						}}
						onkeydown={(e) => e.stopPropagation()}
					>
						<Icon icon={pencilIcon} class="size-4.5 shrink-0" aria-hidden="true" />
					</button>
					{@render addButton(node.id, node.title)}
				</span>
			{/if}
			<span class="badge preset-tonal-surface text-xs" title="{node.count} bookmarks">
				{node.count}
			</span>
		</span>
		{#if node.notes}
			<span class="line-clamp-2 text-xs text-surface-700 dark:text-surface-200">{node.notes}</span>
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

<svelte:window {onkeydown} />

<nav aria-label="Folders">
	<!-- The link covers the whole row (after:inset-0), so the + button sits
	     beside it rather than inside it. -->
	<div
		class="relative mb-1 flex items-center gap-2 rounded-base px-2 py-1.5 font-semibold transition hover:preset-tonal {selected ||
		pinnedView
			? ''
			: 'preset-tonal-primary'} {dropClass('')}"
		{...dropTarget('')}
	>
		<a
			href={resolve('/')}
			aria-keyshortcuts="Alt+0"
			class="flex-1 after:absolute after:inset-0 after:rounded-base"
			aria-current={selected || pinnedView ? undefined : 'page'}
		>
			All bookmarks
		</a>
		{#if linkzData.write}
			{@render addButton('', 'All bookmarks')}
		{/if}
		<span class="badge preset-tonal-surface text-xs">{total}</span>
	</div>
	<div
		class="relative mb-2 flex items-center gap-2 rounded-base px-2 py-1.5 font-semibold transition hover:preset-tonal {pinnedView
			? 'preset-tonal-primary'
			: ''}"
	>
		<Icon
			icon={pinIcon}
			class="size-4 shrink-0 text-primary-500 [&_path]:fill-current"
			aria-hidden="true"
		/>
		<a
			href={resolve('/pinned')}
			aria-keyshortcuts="Alt+1"
			class="flex-1 after:absolute after:inset-0 after:rounded-base"
			aria-current={pinnedView ? 'page' : undefined}
		>
			Pinned
		</a>
		<span class="badge preset-tonal-surface text-xs">{pinned}</span>
	</div>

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
