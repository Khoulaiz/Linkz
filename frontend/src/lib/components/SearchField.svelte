<script lang="ts">
	import Icon from '@iconify/svelte';
	import searchIcon from '@iconify-icons/lucide/search';
	import { onDestroy, onMount } from 'svelte';
	import { afterNavigate } from '$app/navigation';
	import { search } from '#lib/data.svelte.ts';

	const delay = 200; // ms after the last key stroke

	let text = $state(search.query);
	let input: HTMLInputElement;
	let timer: ReturnType<typeof setTimeout> | undefined;

	function apply(now = false) {
		clearTimeout(timer);
		if (now) search.query = text;
		else timer = setTimeout(() => (search.query = text), delay);
	}

	// Escape clears the search wherever the focus is, unless something else
	// (an open menu) already handled it.
	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'Escape' || e.defaultPrevented || !text) return;
		e.preventDefault();
		text = '';
		apply(true);
		input.focus();
	}

	// Ready to type on page load, like a search engine's start page.
	onMount(() => input.focus());
	// Also after picking a folder in the tree, so typing searches it right away.
	// Deferred: SvelteKit's focus reset may clear the selection in a timeout after
	// navigating, which blurs the input in Safari and Firefox.
	afterNavigate(() => setTimeout(() => input?.focus()));
	onDestroy(() => clearTimeout(timer));
</script>

<svelte:window {onkeydown} />

<search class="relative mb-6 block">
	<Icon
		icon={searchIcon}
		class="pointer-events-none absolute top-1/2 left-5 size-5 -translate-y-1/2 text-surface-600-400"
		aria-hidden="true"
	/>
	<input
		type="search"
		class="input rounded-full py-3 ps-13 pe-5 text-lg shadow-sm"
		placeholder="Search bookmarks"
		aria-label="Search bookmarks"
		autocomplete="off"
		spellcheck="false"
		bind:this={input}
		bind:value={text}
		oninput={() => apply()}
	/>
</search>
