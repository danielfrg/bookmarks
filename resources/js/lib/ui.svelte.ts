/** UI state shared between the layout's top bar and the pages. */
export const ui = $state({
    /** The tags side panel on narrow screens. */
    panelOpen: false,
    helpOpen: false,
    /** Bulk select mode on the list, toggled from the top bar. */
    selecting: false,
});
