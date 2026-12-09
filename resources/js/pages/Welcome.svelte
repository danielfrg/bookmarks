<script lang="ts">
    import ArrowIcon from '../welcome/ArrowIcon.svelte';
    import LaravelWordmark from '../welcome/LaravelWordmark.svelte';
    import RustArtwork from '../welcome/RustArtwork.svelte';
    import TimelineDot from '../welcome/TimelineDot.svelte';

    let { laravelVersion }: { laravelVersion: string } = $props();
</script>

<svelte:head>
    <title>Laravel</title>
</svelte:head>

<div class="flex min-h-screen flex-col items-center bg-[#FDFDFC] p-6 text-[#1b1b18] lg:justify-center lg:p-8 dark:bg-[#0a0a0a]">
    <div class="flex w-full items-center justify-center opacity-100 transition-opacity duration-750 lg:grow starting:opacity-0">
        <main class="group flex w-full max-w-[335px] flex-col-reverse rounded-lg shadow-[0px_1px_2px_rgba(0,0,0,0.04),0px_12px_32px_-12px_rgba(0,0,0,0.1)] lg:max-w-4xl lg:flex-row dark:shadow-none">
            <div class="relative z-10 flex-1 rounded-br-lg rounded-bl-lg bg-white p-6 pb-6 text-[13px] leading-[20px] shadow-[inset_0px_0px_0px_1px_rgba(26,26,0,0.16)] lg:rounded-tl-lg lg:rounded-br-none lg:px-20 lg:pt-14 lg:pb-10 dark:bg-[#161615] dark:text-[#EDEDEC] dark:shadow-[inset_0px_0px_0px_1px_#fffaed2d]">
                <LaravelWordmark class="mb-6 h-[18px] w-auto text-zinc-900 dark:text-[#EDEDEC]" />

                <h1 class="mb-1 font-medium">Let's get started</h1>
                <p class="mb-2 text-[#706f6c] dark:text-[#A1A09A]">
                    With so many options available to you,
                    <br /> we suggest you start with the following:
                </p>

                <ul class="mb-4 flex flex-col lg:mb-6">
                    <li class="relative flex items-center gap-4 py-2 before:absolute before:top-1/2 before:bottom-0 before:left-[0.4rem] before:border-l before:border-[#e3e3e0] dark:before:border-[#3E3E3A]">
                        <TimelineDot />
                        <span>
                            Read the
                            <a
                                href="https://laravel.com/rust/docs"
                                target="_blank"
                                rel="noreferrer"
                                class="ml-1 inline-flex items-center space-x-1 font-medium text-zinc-900 underline underline-offset-4 hover:text-black dark:text-[#EDEDEC] dark:hover:text-white"
                            >
                                <span>Documentation</span>
                                <ArrowIcon />
                            </a>
                        </span>
                    </li>
                    <li class="relative flex items-center gap-4 py-2 before:absolute before:top-0 before:bottom-1/2 before:left-[0.4rem] before:border-l before:border-[#e3e3e0] dark:before:border-[#3E3E3A]">
                        <TimelineDot />
                        <span>
                            Explore
                            <a
                                href="https://laravel.com/rust"
                                target="_blank"
                                rel="noreferrer"
                                class="ml-1 inline-flex items-center space-x-1 font-medium text-zinc-900 underline underline-offset-4 hover:text-black dark:text-[#EDEDEC] dark:hover:text-white"
                            >
                                <span>Laravel Rust</span>
                                <ArrowIcon />
                            </a>
                        </span>
                    </li>
                </ul>

                <ul class="flex gap-3 text-sm leading-normal">
                    <li>
                        <a
                            href="https://cloud.laravel.com"
                            target="_blank"
                            rel="noreferrer"
                            class="inline-block rounded-sm border border-black bg-[#1b1b18] px-5 py-1.5 text-sm leading-normal text-white hover:border-black hover:bg-black dark:border-[#eeeeec] dark:bg-[#eeeeec] dark:text-[#1C1C1A] dark:hover:border-white dark:hover:bg-white"
                        >
                            Deploy now
                        </a>
                    </li>
                </ul>

                <p class="mt-6 text-[#706f6c] lg:mt-8 dark:text-[#A1A09A]">
                    Laravel Rust v{laravelVersion}
                </p>
            </div>

            <div class="relative -mb-px aspect-[335/364] w-full shrink-0 overflow-hidden rounded-t-lg lg:mb-0 lg:-ml-px lg:aspect-auto lg:w-[438px] lg:rounded-t-none lg:rounded-r-lg">
                <RustArtwork />
                <div class="pointer-events-none absolute inset-x-0 bottom-0 z-20 h-14 bg-gradient-to-t from-black/35 via-black/10 to-transparent lg:inset-x-auto lg:inset-y-0 lg:left-0 lg:h-auto lg:w-16 lg:bg-gradient-to-r"></div>
                <div class="pointer-events-none absolute inset-0 z-20 rounded-t-lg shadow-[inset_0px_0px_0px_1px_rgba(26,26,0,0.16),inset_0px_0px_32px_rgba(0,0,0,0.28)] lg:rounded-t-none lg:rounded-r-lg dark:shadow-[inset_0px_0px_0px_1px_#fffaed2d,inset_0px_0px_32px_rgba(0,0,0,0.35)]"></div>
            </div>
        </main>
    </div>
</div>
