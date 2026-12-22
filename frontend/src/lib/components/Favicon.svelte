<script lang="ts" module>
	import type { Snippet } from 'svelte';
	import { loadFavicon, type Favicon } from '#lib/linkz.ts';

	// The icon by mode and site, so all cards of a site ask only once per page load.
	const icons = new Map<string, Promise<Favicon | undefined>>();
</script>

<script lang="ts">
	import { appearance } from '#lib/data.svelte.ts';

	// The icon of a bookmark's site that fits the light or dark mode. It shows
	// once it is loaded, and never if there is none; nothing waits for it. The
	// server is asked only when the bookmark is near the visible part.
	let {
		url,
		site,
		class: className,
		/** fallback is shown as long as there is no icon. */
		fallback
	}: { url: string; site: string; class: string; fallback?: Snippet } = $props();

	let near = $state(false);
	let icon = $state<Favicon>();

	function whenNear(el: HTMLElement) {
		const observer = new IntersectionObserver(
			(entries) => {
				if (!entries.some((e) => e.isIntersecting)) return;
				observer.disconnect();
				near = true;
			},
			{ rootMargin: '300px' }
		);
		observer.observe(el);
		return () => observer.disconnect();
	}

	// Runs again when the mode changes; the old icon stays until the new one is there.
	$effect(() => {
		if (!near) return;
		const { mode } = appearance;
		const key = `${mode} ${site}`;
		let loading = icons.get(key);
		if (!loading) icons.set(key, (loading = loadFavicon(url, mode)));
		let current = true;
		void loading.then((i) => {
			if (current) icon = i;
		});
		return () => (current = false);
	});
</script>

{#if !near}
	<span class="absolute" {@attach whenNear}></span>
{/if}
{#if icon}
	<!-- Unless made for dark backgrounds, an icon gets a light tile in dark mode:
	     it may be black. scheme-* does the same for an SVG with both variants. -->
	<img
		src={icon.src}
		alt=""
		class="rounded-xs object-contain {icon.dark
			? 'scheme-dark'
			: 'scheme-light dark:bg-surface-100 dark:p-px'} {className}"
		onerror={() => (icon = undefined)}
	/>
{:else}
	{@render fallback?.()}
{/if}
