<script lang="ts" module>
	import { loadFavicon } from '#lib/linkz.ts';

	// The icon by site, so all cards of a site ask only once per page load.
	const icons = new Map<string, Promise<string | undefined>>();
</script>

<script lang="ts">
	// The icon of a bookmark's site, in front of the title. It shows once it is
	// loaded, and never if there is none; nothing waits for it. The server is
	// asked only when the card is near the visible part.
	let { url, site }: { url: string; site: string } = $props();

	let src = $state<string>();
	let broken = $state(false);

	function whenNear(el: HTMLElement) {
		const observer = new IntersectionObserver(
			(entries) => {
				if (!entries.some((e) => e.isIntersecting)) return;
				observer.disconnect();
				let icon = icons.get(site);
				if (!icon) icons.set(site, (icon = loadFavicon(url)));
				void icon.then((s) => (src = s));
			},
			{ rootMargin: '300px' }
		);
		observer.observe(el);
		return () => observer.disconnect();
	}
</script>

{#if !src}
	<span class="absolute" {@attach whenNear}></span>
{:else if !broken}
	<!-- The light tile in dark mode keeps black icons visible. -->
	<img
		{src}
		alt=""
		class="me-1.5 inline-block size-4 rounded-xs object-contain align-[-0.125em] dark:bg-surface-100 dark:p-px"
		onerror={() => (broken = true)}
	/>
{/if}
