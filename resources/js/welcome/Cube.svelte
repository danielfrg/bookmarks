<script lang="ts">
    import { cubeFaces } from './lattice';

    let {
        x,
        y,
        side,
        fills,
        highlight,
    }: {
        x: number;
        y: number;
        side: number;
        fills: { top: string; front: string; side: string };
        highlight?: string;
    } = $props();

    const faces = $derived(cubeFaces(x, y, side));
</script>

<polygon points={faces.side} fill={fills.side} />
<polygon points={faces.top} fill={fills.top} />
<polygon points={faces.front} fill={fills.front} />
{#if highlight}
    <polyline
        points={faces.ridge}
        fill="none"
        stroke={highlight}
        stroke-opacity={0.5}
        stroke-width={0.75}
        stroke-linejoin="round"
        stroke-linecap="round"
    />
{/if}
