<script lang="ts">
    import Cube from './Cube.svelte';
    import { ATOMS, BONDS, GRAYS, HEIGHT, OXYGEN, OXYGEN_ATOMS, SPREAD_MS, WIDTH } from './lattice';

    /**
     * Laravel Rust's hero artwork: a lattice of iron atoms, shaded charcoal cubes joined by thin bonds, floating on a
     * dark field. On hover oxygen drifts in from the edges and locks into the lattice, and from the top-left corner
     * outward each iron cube it reaches oxidizes: it swells slightly, darkens, and turns dull.
     */
    const id = $props.id();
    const grain = `${id}-face-grain`;
    const noise = `${id}-noise`;
</script>

<div class="absolute inset-0 bg-[#232321]">
    <div
        class="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_52%_46%,rgba(255,255,248,0.08)_0%,rgba(0,0,0,0.28)_100%)]"
    ></div>
    <svg
        xmlns="http://www.w3.org/2000/svg"
        aria-hidden="true"
        class="pointer-events-none absolute inset-0 z-10 overflow-hidden mix-blend-overlay"
        width="100%"
        height="100%"
        preserveAspectRatio="none"
        style="opacity: 0.75"
    >
        <defs>
            <filter id={noise}>
                <feTurbulence type="turbulence" baseFrequency={1} numOctaves="1" stitchTiles="stitch" />
                <feColorMatrix type="matrix" values="0 0 0 0 0  0 0 0 0 0  0 0 0 0 0  0 0 0 0.8 0" />
            </filter>
        </defs>
        <rect width="100%" height="100%" filter={`url(#${noise})`} />
    </svg>
    <svg
        aria-hidden="true"
        viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
        preserveAspectRatio="xMidYMid meet"
        class="absolute inset-0 size-full overflow-visible"
    >
        <defs>
            <filter id={grain} x="0" y="0" width="100%" height="100%" color-interpolation-filters="sRGB">
                <feTurbulence
                    type="fractalNoise"
                    baseFrequency="0.9"
                    numOctaves="2"
                    stitchTiles="stitch"
                    result="turbulence"
                />
                <feColorMatrix
                    in="turbulence"
                    type="matrix"
                    values="0.33 0.33 0.33 0 0  0.33 0.33 0.33 0 0  0.33 0.33 0.33 0 0  0 0 0 0 1"
                    result="noise"
                />
                <feComposite
                    in="SourceGraphic"
                    in2="noise"
                    operator="arithmetic"
                    k1="0"
                    k2="1"
                    k3={0.6}
                    k4={-0.3}
                    result="speckled"
                />
                <feComposite in="speckled" in2="SourceGraphic" operator="in" />
            </filter>
            <linearGradient id={`${id}-iron`} x1="0" y1="0" x2="1" y2="1">
                <stop offset="0" stop-color={GRAYS[8]} />
                <stop offset="1" stop-color={GRAYS[4]} />
            </linearGradient>
            <linearGradient id={`${id}-oxide`} x1="0" y1="0" x2="1" y2="1">
                <stop offset="0" stop-color={GRAYS[4]} />
                <stop offset="1" stop-color={GRAYS[1]} />
            </linearGradient>
        </defs>
        <g>
            {#each BONDS as { from, to }, index (index)}
                <line
                    x1={from.x}
                    y1={from.y}
                    x2={to.x}
                    y2={to.y}
                    stroke={from.isBack ? GRAYS[4] : GRAYS[6]}
                    stroke-width={1.25}
                />
            {/each}
            {#each ATOMS as { isBack, x, y, wave }, index (index)}
                {@const side = isBack ? 14 : 18}
                <g opacity={isBack ? 0.55 : 1}>
                    <g filter={`url(#${grain})`}>
                        <Cube
                            {x}
                            {y}
                            {side}
                            fills={{ top: GRAYS[9], front: `url(#${id}-iron)`, side: GRAYS[2] }}
                            highlight={GRAYS[11]}
                        />
                    </g>
                    <g
                        style:transition-delay={`${wave * SPREAD_MS + 250}ms`}
                        class="origin-center scale-90 opacity-0 transition-[opacity,scale] duration-500 ease-out [transform-box:fill-box] group-hover:scale-110 group-hover:opacity-100 motion-reduce:transition-none"
                    >
                        <Cube
                            {x}
                            {y}
                            {side}
                            fills={{ top: GRAYS[5], front: `url(#${id}-oxide)`, side: GRAYS[0] }}
                        />
                    </g>
                </g>
            {/each}
            {#each OXYGEN_ATOMS as { x, y, from: [fromX, fromY], wave }, index (index)}
                <g
                    style:--from-x={`${fromX}px`}
                    style:--from-y={`${fromY}px`}
                    style:transition-delay={`${wave * SPREAD_MS}ms`}
                    class="translate-x-(--from-x) translate-y-(--from-y) opacity-0 transition-[translate,opacity] duration-500 ease-out group-hover:translate-x-0 group-hover:translate-y-0 group-hover:opacity-100 motion-reduce:transition-none"
                >
                    <Cube {x} {y} side={7} fills={OXYGEN} />
                </g>
            {/each}
        </g>
    </svg>
</div>
