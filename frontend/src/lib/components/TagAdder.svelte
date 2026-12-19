<script lang="ts">
	import { Combobox, Portal, useListCollection } from '@skeletonlabs/skeleton-svelte';
	import Icon from '@iconify/svelte';
	import plusIcon from '@iconify-icons/lucide/plus';
	import { tick } from 'svelte';
	import { linkzData } from '#lib/data.svelte.ts';
	import { normalizeTag, usedTags } from '#lib/linkz.ts';

	// A + button that turns into an inline editor for a new tag. Return or
	// leaving the field adds the tag, Esc cancels (a first Esc closes an open list). A drop-down offers the
	// tags of the file that the bookmark does not have yet; picking one
	// completes the draft. It starts open: the combobox misses the focus the
	// input gets when it appears, and would not open on typing otherwise.
	let { tags, onadd }: { tags: string[]; onadd: (tag: string) => void } = $props();

	const id = $props.id();
	/** editing shows the input instead of the + button. */
	let editing = $state(false);
	let draft = $state('');
	let addButton = $state<HTMLButtonElement>();
	const duplicate = $derived(tags.includes(draft));
	/** highlighted is the suggestion the arrow keys are on; Return picks it. */
	let highlighted = $state<string | null>(null);
	// Only read while editing, so only computed then. Only tags that start
	// with the draft, ignoring case.
	const collection = $derived.by(() => {
		const d = draft.toLowerCase();
		const items = usedTags(linkzData.file?.bookmarks ?? [])
			.map(([tag]) => tag)
			.filter((t) => !tags.includes(t) && t.toLowerCase().startsWith(d));
		return useListCollection({ items, itemToString: (t) => t, itemToValue: (t) => t });
	});

	// White space becomes "_" and a leading "#" goes while typing; the caret
	// stays on the same character.
	function oninput(e: Event & { currentTarget: HTMLInputElement }) {
		const el = e.currentTarget;
		const tag = normalizeTag(el.value);
		if (tag !== el.value) {
			const caret = Math.max(0, (el.selectionStart ?? 0) - (el.value.length - tag.length));
			el.value = tag;
			el.setSelectionRange(caret, caret);
		}
		draft = el.value;
	}

	/** finish closes the editor and adds the draft unless it is empty or a duplicate. */
	async function finish(refocus: boolean, cancel = false) {
		if (!editing) return; // the input fires blur when it is removed
		editing = false;
		// Read now: the combobox may still change draft while it goes away.
		const tag = cancel || duplicate ? '' : draft;
		if (refocus) {
			await tick();
			addButton?.focus();
		}
		if (tag) onadd(tag);
	}

	function onkeydown(e: KeyboardEvent) {
		// Runs before the combobox: Return on a suggestion is left to it.
		if (e.key === 'Enter' && !e.isComposing && highlighted === null) {
			// preventDefault also keeps a form from being submitted.
			e.preventDefault();
			if (!duplicate) void finish(true);
		} else if (e.key === 'Escape') {
			// Keeps the search field from clearing; a dialog checks data-tag-editor.
			e.preventDefault();
			void finish(true, true);
		}
	}
</script>

{#if editing}
	<Combobox
		class="inline-block"
		{collection}
		inputValue={draft}
		onInputValueChange={(e) => (draft = normalizeTag(e.inputValue))}
		onHighlightChange={(e) => (highlighted = e.highlightedValue)}
		allowCustomValue
		defaultOpen
		selectionBehavior="replace"
		positioning={{ placement: 'bottom-start' }}
	>
		<Combobox.Control>
			<Combobox.Input
				class="input h-6 w-36 rounded-base px-2 text-xs {duplicate
					? 'border-error-500 ring-error-500'
					: ''}"
				placeholder="new tag"
				data-tag-editor
				aria-label="New tag, Return adds, Esc cancels"
				aria-invalid={duplicate}
				aria-describedby={duplicate ? `${id}-dup` : undefined}
				spellcheck="false"
				{oninput}
				{onkeydown}
				onblur={() => finish(false)}
				{@attach (el) => el.focus()}
			/>
		</Combobox.Control>
		<!-- z-[60]: above the edit dialog. -->
		<Portal>
			<Combobox.Positioner class="z-[60]">
				<Combobox.Content
					class="max-h-60 overflow-y-auto card bg-surface-100-900 p-1 shadow-xl empty:hidden"
				>
					{#each collection.items as tag (tag)}
						<Combobox.Item
							item={tag}
							class="cursor-pointer rounded-base px-2 py-1 text-xs data-highlighted:preset-tonal-primary"
						>
							<Combobox.ItemText>#{tag}</Combobox.ItemText>
						</Combobox.Item>
					{/each}
				</Combobox.Content>
			</Combobox.Positioner>
		</Portal>
	</Combobox>
	{#if duplicate}
		<span id="{id}-dup" class="ms-1 text-xs text-error-600-400">already tagged</span>
	{/if}
{:else}
	<button
		type="button"
		class="badge h-6 px-1.5 text-xs text-secondary-700-300 hover:preset-filled-secondary-500"
		title="Add a tag"
		aria-label="Add a tag"
		onclick={() => {
			draft = '';
			editing = true;
		}}
		bind:this={addButton}
	>
		<Icon icon={plusIcon} class="size-4.5 shrink-0" aria-hidden="true" />
	</button>
{/if}
