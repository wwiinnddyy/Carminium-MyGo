package app

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func strokeIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

func fillIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor">` + paths + `</svg>`))
}

var (
	// Primary Navigation (Material Symbols Rounded aligned)
	iconDiscover     = fillIcon(`<path d="M10.5 3.2c.3-.8 1.4-.8 1.7 0l1.4 3.6c.2.5.6.9 1.1 1.1l3.6 1.4c.8.3.8 1.4 0 1.7l-3.6 1.4c-.5.2-.9.6-1.1 1.1l-1.4 3.6c-.3.8-1.4.8-1.7 0l-1.4-3.6c-.2-.5-.6-.9-1.1-1.1L4.4 11c-.8-.3-.8-1.4 0-1.7l3.6-1.4c.5-.2.9-.6 1.1-1.1l1.4-3.6ZM18.5 14.5c.2-.5.9-.5 1.1 0l.6 1.5c.1.2.3.4.5.5l1.5.6c.5.2.5.9 0 1.1l-1.5.6c-.2.1-.4.3-.5.5l-.6 1.5c-.2.5-.9.5-1.1 0l-.6-1.5c-.1-.2-.3-.4-.5-.5l-1.5-.6c-.5-.2-.5-.9 0-1.1l1.5-.6c.2-.1.4-.3.5-.5l.6-1.5Z"/>`)
	iconHome         = iconDiscover
	iconExplore      = strokeIcon(`<circle cx="12" cy="12" r="9"/><polygon points="15.8 8.2 13.7 13.7 8.2 15.8 10.3 10.3 15.8 8.2" fill="currentColor" stroke="none"/>`)
	iconMusic        = fillIcon(`<path d="M12 3v10.55A4 4 0 1 0 14 17V7h4V3h-6Z"/>`)
	iconAlbum        = strokeIcon(`<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="3"/><circle cx="12" cy="12" r="1" fill="currentColor" stroke="none"/>`)
	iconArtist       = strokeIcon(`<circle cx="12" cy="8" r="3.8"/><path d="M5 19.5c0-3.4 3.1-5.5 7-5.5s7 2.1 7 5.5"/>`)
	iconArtistFill   = fillIcon(`<circle cx="12" cy="8" r="4"/><path d="M4.5 19.5c0-3.6 3.4-5.7 7.5-5.7s7.5 2.1 7.5 5.7c0 .8-.7 1.5-1.5 1.5H6c-.8 0-1.5-.7-1.5-1.5Z"/>`)
	iconFolder       = strokeIcon(`<path d="M3 7.5A2.5 2.5 0 0 1 5.5 5h4.2l2 2.2h6.8A2.5 2.5 0 0 1 21 9.7v7.8a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 17.5v-10Z"/>`)
	iconHistory      = strokeIcon(`<path d="M3.5 12a8.5 8.5 0 1 0 2.5-6L3.5 8.5"/><path d="M3.5 4v4.5H8"/><path d="M12 7.5V12l3 2"/>`)
	iconHeart        = strokeIcon(`<path d="M19.8 8.6c0 4.3-7.8 9.9-7.8 9.9S4.2 12.9 4.2 8.6A4.5 4.5 0 0 1 12 5.9a4.5 4.5 0 0 1 7.8 2.7Z"/>`)
	iconHeartFilled  = fillIcon(`<path d="M20.3 8.6c0 4.6-8.3 10.6-8.3 10.6S3.7 13.2 3.7 8.6A4.9 4.9 0 0 1 12 5.5a4.9 4.9 0 0 1 8.3 3.1Z"/>`)
	iconPlaylist     = strokeIcon(`<path d="M4 6h12M4 10.5h12M4 15h8"/><path d="M18 11v7"/><circle cx="16" cy="18.5" r="2"/>`)
	iconSearch       = strokeIcon(`<circle cx="10.8" cy="10.8" r="6.8"/><path d="m16 16 4.6 4.6"/>`)
	iconSettings     = strokeIcon(`<circle cx="12" cy="12" r="3"/><path d="m19.4 15 .1.1a1.7 1.7 0 0 1-2.4 2.4l-.1-.1a1.7 1.7 0 0 0-2.9 1.2v.2a1.7 1.7 0 0 1-3.4 0v-.2a1.7 1.7 0 0 0-2.9-1.2l-.1.1a1.7 1.7 0 0 1-2.4-2.4l.1-.1a1.7 1.7 0 0 0-1.2-2.9H4a1.7 1.7 0 0 1 0-3.4h.2A1.7 1.7 0 0 0 5.4 5.8l-.1-.1a1.7 1.7 0 0 1 2.4-2.4l.1.1a1.7 1.7 0 0 0 2.9-1.2V2a1.7 1.7 0 0 1 3.4 0v.2a1.7 1.7 0 0 0 2.9 1.2l.1-.1a1.7 1.7 0 0 1 2.4 2.4l-.1.1a1.7 1.7 0 0 0 1.2 2.9h.2a1.7 1.7 0 0 1 0 3.4h-.2a1.7 1.7 0 0 0-1.2 2.9Z"/>`)
	iconAbout        = strokeIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5m0-8h.01"/>`)

	// Transport & Player Controls
	iconPlay         = fillIcon(`<path d="M7.5 5.2v13.6c0 .8.9 1.3 1.6.9l10.8-6.8c.6-.4.6-1.3 0-1.7L9.1 4.3c-.7-.4-1.6.1-1.6.9Z"/>`)
	iconPause        = fillIcon(`<rect x="6" y="4.5" width="4.2" height="15" rx="1.6"/><rect x="13.8" y="4.5" width="4.2" height="15" rx="1.6"/>`)
	iconPrevious     = fillIcon(`<rect x="5.5" y="5.5" width="2.2" height="13" rx="1.1"/><path d="M18.5 6.1v11.8c0 .8-.9 1.3-1.6.8l-7.9-5.9a1 1 0 0 1 0-1.6l7.9-5.9c.7-.5 1.6 0 1.6.8Z"/>`)
	iconNext         = fillIcon(`<rect x="16.3" y="5.5" width="2.2" height="13" rx="1.1"/><path d="M5.5 6.1v11.8c0 .8.9 1.3 1.6.8l7.9-5.9a1 1 0 0 0 0-1.6L7.1 5.3c-.7-.5-1.6 0-1.6.8Z"/>`)
	iconShuffle      = strokeIcon(`<path d="M16 4h4v4m0-4-6.5 6.5M4 7h2.5c1.3 0 2.5.6 3.3 1.7l4.4 6.6c.8 1.1 2 1.7 3.3 1.7H20m-4 3h4v-4M4 17h2.5c1.3 0 2.5-.6 3.3-1.7"/>`)
	iconRepeat       = strokeIcon(`<path d="m17 3 3.5 3.5L17 10"/><path d="M4 11V9a2.5 2.5 0 0 1 2.5-2.5h14"/><path d="m7 21-3.5-3.5L7 14"/><path d="M20 13v2a2.5 2.5 0 0 1-2.5 2.5h-14"/>`)
	iconRepeatOne    = strokeIcon(`<path d="m17 3 3.5 3.5L17 10"/><path d="M4 11V9a2.5 2.5 0 0 1 2.5-2.5h14"/><path d="m7 21-3.5-3.5L7 14"/><path d="M20 13v2a2.5 2.5 0 0 1-2.5 2.5h-14"/><path d="M12 9.5v5M11 10.5l1-1"/>`)
	iconVolume       = strokeIcon(`<path d="M11 5.5 6.5 9.2H3.5v5.6h3L11 18.5Z"/><path d="M15 9.2a4.5 4.5 0 0 1 0 5.6m2.8-8.2a8.2 8.2 0 0 1 0 10.8"/>`)
	iconVolumeMute   = strokeIcon(`<path d="M11 5.5 6.5 9.2H3.5v5.6h3L11 18.5Z"/><path d="m15.5 9.5 5 5m0-5-5 5"/>`)
	iconQueue        = strokeIcon(`<path d="M4 6h12M4 11h12M4 16h8"/><path d="M19 14.5v6m-3-3h6"/>`)
	iconLyrics       = strokeIcon(`<path d="M20 14.5a2 2 0 0 1-2 2H7.5L4 20V5.5a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2Z"/><path d="M8 8.5h8M8 12h5.5"/>`)
	iconGraphicEq    = strokeIcon(`<path d="M4 10v4M8 7v10M12 4v16M16 7v10M20 10v4"/>`)

	// Chrome, Menus, Layout & Settings Icons
	iconBack         = strokeIcon(`<path d="M19 12H5m6 6-6-6 6-6"/>`)
	iconForward      = strokeIcon(`<path d="m9 18 6-6-6-6"/>`)
	iconDown         = strokeIcon(`<path d="m6 9 6 6 6-6"/>`)
	iconUp           = strokeIcon(`<path d="m6 15 6-6 6 6"/>`)
	iconMoreVert     = fillIcon(`<circle cx="12" cy="5.5" r="1.7"/><circle cx="12" cy="12" r="1.7"/><circle cx="12" cy="18.5" r="1.7"/>`)
	iconMore         = fillIcon(`<circle cx="5.5" cy="12" r="1.7"/><circle cx="12" cy="12" r="1.7"/><circle cx="18.5" cy="12" r="1.7"/>`)
	iconFullscreen   = strokeIcon(`<path d="M8 4H5a1 1 0 0 0-1 1v3m12-4h3a1 1 0 0 1 1 1v3M8 20H5a1 1 0 0 1-1-1v-3m12 4h3a1 1 0 0 0 1-1v-3"/>`)
	iconDockRight    = strokeIcon(`<rect x="3.5" y="4.5" width="17" height="15" rx="2.5"/><path d="M14 4.5v15"/>`)
	iconTranslate    = strokeIcon(`<path d="M4 6h10M9 4v2m-3 0c0 4 2.5 7 6 9m-1.5-9c-.5 3.5-2.5 6.5-6 9"/><path d="M14 19l3-8 3 8m-5-2.5h4"/>`)
	iconTune         = strokeIcon(`<path d="M4 7h10m4 0h2M4 17h4m4 0h8"/><circle cx="16" cy="7" r="2"/><circle cx="10" cy="17" r="2"/>`)
	iconPalette      = strokeIcon(`<path d="M12 3a9 9 0 1 0 0 18h1.2a2.3 2.3 0 0 0 1.7-3.9 2.2 2.2 0 0 1 1.6-3.6H18a3 3 0 0 0 3-3A7.5 7.5 0 0 0 12 3Z"/><circle cx="8" cy="10" r="1" fill="currentColor"/><circle cx="12" cy="7.5" r="1" fill="currentColor"/><circle cx="16" cy="10" r="1" fill="currentColor"/>`)
	iconTextFields   = strokeIcon(`<path d="M4 6h12M10 6v13M14 12h6M17 12v7"/>`)
	iconHeadphones   = strokeIcon(`<path d="M4 13a8 8 0 0 1 16 0v5a2 2 0 0 1-2 2h-1a1.5 1.5 0 0 1-1.5-1.5v-4A1.5 1.5 0 0 1 17 13h3M4 13h3a1.5 1.5 0 0 1 1.5 1.5v4A1.5 1.5 0 0 1 7 20H6a2 2 0 0 1-2-2v-5Z"/>`)
	iconGamepad      = strokeIcon(`<rect x="2.5" y="7" width="19" height="10" rx="5"/><path d="M7.5 10v4m-2-2h4"/><circle cx="15.5" cy="11" r=".8" fill="currentColor"/><circle cx="17.5" cy="13" r=".8" fill="currentColor"/>`)
	iconCloud        = strokeIcon(`<path d="M7 18h10a4 4 0 0 0 .8-7.9A5.5 5.5 0 0 0 7.2 8.5 3.8 3.8 0 0 0 7 18Z"/>`)
	iconMemory       = strokeIcon(`<rect x="6" y="6" width="12" height="12" rx="2"/><rect x="9.5" y="9.5" width="5" height="5" rx="0.8"/><path d="M9 3v3m6-3v3M9 18v3m6-3v3M3 9h3m-3 6h3m12-6h3m-3 6h3"/>`)
	iconPiP          = strokeIcon(`<rect x="3" y="5" width="18" height="14" rx="2.5"/><rect x="12" y="11" width="6.5" height="5" rx="1.2" fill="currentColor" stroke="none"/>`)
	iconRadioChecked = strokeIcon(`<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="4" fill="currentColor" stroke="none"/>`)
	iconRefresh      = strokeIcon(`<path d="M20 12a8 8 0 1 1-2.3-5.7L20 8.5"/><path d="M20 4v4.5h-4.5"/>`)
	iconSort         = strokeIcon(`<path d="M4 7h16M4 12h11M4 17h6"/>`)
	iconAdd          = strokeIcon(`<path d="M12 5v14M5 12h14"/>`)
	iconDelete       = strokeIcon(`<path d="M4 6.5h16M9 6.5V4.5h6v2m-9 0 .8 12.5a1.5 1.5 0 0 0 1.5 1.5h7.4a1.5 1.5 0 0 0 1.5-1.5L18 6.5"/>`)
	iconCheck        = strokeIcon(`<path d="m5 12.5 4.2 4.2L19 7"/>`)
	iconClose        = strokeIcon(`<path d="m6 6 12 12M18 6 6 18"/>`)
	iconChevron      = strokeIcon(`<path d="m9 18 6-6-6-6"/>`)
	iconError        = strokeIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 7.5v5.5m0 3.5h.01"/>`)
	iconLoading      = strokeIcon(`<path d="M20 12a8 8 0 1 1-2.3-5.7"/>`)
	iconRocket       = strokeIcon(`<path d="M5 19c1.5-1.5 3-1.5 4.5-3l7-7a5 5 0 0 0 1.5-4.5A5 5 0 0 0 13.5 6l-7 7c-1.5 1.5-1.5 3-3 4.5Z"/><path d="m9 15-4 4"/>`)
	iconTrending     = strokeIcon(`<path d="m4 16 5.5-5.5 3.5 3.5 6.5-7"/><path d="M15 7h4.5v4.5"/>`)
	iconPriorityHigh = fillIcon(`<circle cx="12" cy="19" r="2"/><rect x="10.5" y="3.5" width="3" height="11.5" rx="1.5"/>`)
	iconBugReport    = strokeIcon(`<path d="M9 9h6v5a3 3 0 0 1-6 0V9Z"/><path d="M10 9V7.5a2 2 0 1 1 4 0V9M4.5 11.5h4.5m6 0h4.5M5.5 7.5l3.5 2m9.5-2-3.5 2M5.5 16.5l3.5-2m9.5 2-3.5-2"/>`)
	iconOpenInNew    = strokeIcon(`<path d="M14 5h5v5m0-5L10 14"/><path d="M19 14v4a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 5 18V7.5A1.5 1.5 0 0 1 6.5 6h4"/>`)
	iconEdit         = strokeIcon(`<path d="M15.5 5.5 18.5 8.5 8.5 18.5H5.5v-3l10-10Z"/>`)
	iconAbc          = strokeIcon(`<path d="M3.5 15.5 6 8.5l2.5 7m-4.2-2.2h3.4M11 8.5v7h2.5a2 2 0 0 0 0-4H11m0 0h2a1.6 1.6 0 0 0 0-3H11M20.5 10.2a3.2 3.2 0 1 0 0 3.6"/>`)
	iconThumbDown    = strokeIcon(`<path d="M15 4H7.8a2 2 0 0 0-1.9 1.4l-1.7 5.5A2 2 0 0 0 6.1 13.5H10l-.8 4.4a1.5 1.5 0 0 0 2.6 1.2L15 15V4Z"/><path d="M15 4h3.5A1.5 1.5 0 0 1 20 5.5v7a1.5 1.5 0 0 1-1.5 1.5H15"/>`)
	iconFilterAlt    = strokeIcon(`<path d="M4.5 5.5h15l-5.8 6.8v5.2l-3.4 1.5v-6.7L4.5 5.5Z"/>`)
	iconCropFree     = strokeIcon(`<path d="M4 9V5.5A1.5 1.5 0 0 1 5.5 4H9m6 0h3.5A1.5 1.5 0 0 1 20 5.5V9m0 6v3.5a1.5 1.5 0 0 1-1.5 1.5H15m-6 0H5.5A1.5 1.5 0 0 1 4 18.5V15"/>`)
	iconVolumeLow    = strokeIcon(`<path d="M11 5.5 6.5 9.2H3.5v5.6h3L11 18.5Z"/><path d="M15.2 9.4a4.2 4.2 0 0 1 0 5.2"/>`)
	iconCopy         = strokeIcon(`<rect x="9" y="9" width="10" height="10" rx="2"/><path d="M5 15V6.5A1.5 1.5 0 0 1 6.5 5H15"/>`)
	iconLock         = strokeIcon(`<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7.5a4 4 0 1 1 8 0V11"/>`)
	iconPlaylistRem  = strokeIcon(`<path d="M4 6h12M4 10.5h12M4 15h7M15 15.5h6"/>`)
	iconGitHub       = fillIcon(`<path d="M12 .3a12 12 0 0 0-3.8 23.4c.6.1.8-.3.8-.6v-2c-3.3.7-4-1.6-4-1.6-.6-1.4-1.4-1.8-1.4-1.8-1.1-.7.1-.7.1-.7 1.2.1 1.8 1.2 1.8 1.2 1.1 1.8 2.8 1.3 3.5 1 .1-.8.4-1.3.8-1.6-2.7-.3-5.5-1.3-5.5-5.9 0-1.3.5-2.4 1.2-3.2-.1-.3-.5-1.5.1-3.2 0 0 1-.3 3.3 1.2a11.5 11.5 0 0 1 6 0c2.3-1.5 3.3-1.2 3.3-1.2.6 1.7.2 2.9.1 3.2.8.8 1.2 1.9 1.2 3.2 0 4.6-2.8 5.6-5.5 5.9.4.4.8 1.1.8 2.2v3.3c0 .3.2.7.8.6A12 12 0 0 0 12 .3Z"/>`)
	iconGitLab       = fillIcon(`<path d="m23.6 9.6-.1-.1L20.3 1a.9.9 0 0 0-1.6 0l-2.2 6.7H7.5L5.3 1a.9.9 0 0 0-1.6 0L.4 9.5l-.1.1a6.3 6.3 0 0 0 2.1 7.2l4.8 3.6 2.4 1.8 1.5 1.1a1.5 1.5 0 0 0 1.8 0l1.5-1.1 2.4-1.8 4.8-3.6a6.3 6.3 0 0 0 2-7.2Z"/>`)
	iconAutoAwesome  = iconDiscover

	// Exact central white note emblem extracted verbatim from Project-Carminium/web/logo.svg
	iconCarminiumNote = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1073 1073" fill="currentColor"><path fill-rule="evenodd" d="M532.299 236.143C481.467 240.864 430.244 259.504 390.136 287.879C369.933 302.172 345.056 325.249 331.001 342.734C294.476 388.175 272.409 439.201 264.63 496.207C262.283 513.41 262.057 549.362 264.185 567.106C270.714 621.557 291.05 673.694 322.141 715.694C366.966 776.246 432.024 818.176 503.319 832.461C523.54 836.512 537.538 837.839 560.019 837.833C582.534 837.828 595.823 836.545 615.879 832.44C677.561 819.815 735.611 784.483 775.26 735.434C785.35 722.23 782.826 703.346 769.622 693.256C756.418 683.166 737.534 685.69 727.444 698.894C692.412 743.159 637.718 773.831 582.898 779.956C530.698 785.788 476.161 772.109 430.274 741.674C365.411 698.656 325.62 631.731 318.435 553.574C317.236 540.521 317.93 513.513 319.776 501.494C333.774 410.307 391.277 338.54 476.149 306.329C499.349 297.525 531.121 291.497 554.349 291.495L561.279 291.494L561.279 559.349L555.883 556.902C523.957 542.426 484.727 550.164 459.068 575.998C447.856 587.287 440.01 601.308 435.46 618.192C433.525 625.37 433.294 627.769 433.31 640.514C433.325 653.406 433.549 655.611 435.612 663.194C444.155 694.592 466.929 718.357 496.69 726.928C523.45 734.635 551.801 729.656 573.459 713.445C592.103 699.49 604.345 679.794 608.725 656.706C609.825 650.906 609.999 634.23 609.999 534.582C609.999 471.107 610.233 419.174 610.519 419.174C610.805 419.174 613.924 421.178 617.449 423.628C626.117 429.651 630.122 432.04 650.901 443.585C679.427 459.435 694.373 470.31 710.073 486.636C716.861 493.696 717.228 493.943 720.879 493.943C724.533 493.943 724.897 493.696 731.742 486.589C745.575 472.223 761.461 451.986 770.483 437.234C775.394 429.204 783.16 412.787 786.377 403.634C807.877 342.434 765.729 301.665 683.729 262.965C652.149 248.069 618.878 238.916 586.059 236.097C574.379 235.094 543.313 235.121 532.299 236.143ZM609.999 309.494C609.999 324.462 611.097 332.692 614.247 341.322C619.295 355.152 628.926 367.275 643.357 377.962C651.641 384.097 656.18 386.719 685.179 402.125C692.571 406.052 702.399 411.777 707.019 414.849C711.639 417.921 715.797 420.523 716.259 420.632C717.439 420.911 725.95 406.871 730.487 397.163C734.065 389.505 737.679 378.545 737.679 375.351C737.679 373.216 720.228 355.418 708.718 345.813C683.892 325.096 654.461 309.436 623.153 300.282C617.682 298.683 612.485 297.374 611.603 297.374C610.099 297.374 609.999 298.128 609.999 309.494ZM512.735 597.695C497.542 600.995 485.827 611.543 480.578 626.654C477.877 634.427 477.843 645.953 480.497 653.694C488.428 676.831 512.956 689.065 535.711 681.236C549.322 676.553 560.777 663.57 563.711 649.503C567.799 629.898 557.99 609.689 540.279 601.23C530.428 596.525 522.694 595.533 512.735 597.695Z"/></svg>`))

	// Compatibility aliases
	iconHeartFill = iconHeartFilled
	iconPrev      = iconPrevious
	iconRepeat1   = iconRepeatOne
	iconPlus      = iconAdd
	iconTrash     = iconDelete
)

// logoDiamondCenters lists the 6 pink diamond-line centers from web/logo.svg
// in 1073×1073 viewBox coordinates (cx, cy, halfDiag, opacity).
var logoDiamonds = []struct {
	cx, cy, r, alpha float32
}{
	{206, 433, 212.6, 0.21},
	{357, 244, 202.6, 0.24},
	{674, 230, 171.6, 0.22},
	{879, 501, 219.6, 0.22},
	{707, 744, 234.6, 0.24},
	{371, 816, 186.6, 0.22},
}

// drawCarminiumDiscBackground paints the outer white ring, inner crimson gradient
// disc, and pink diamond-line texture (optionally drifting upward by driftY in
// 0..1073 viewBox units, matching web/pages/now_playing.js:4947-5115).
func drawCarminiumDiscBackground(p *ui.Painter, cx, cy, rad, driftY float32, monochrome bool, monoBg, monoRing s.Color) {
	// Outer ring
	ringCol := s.Hex("#FFFFFF")
	if monochrome {
		ringCol = monoRing
	}
	p.Fill(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}, ringCol, rad)
	// Inner disc (r = 482.85 / 536.5 = 0.90)
	inR := rad * 0.90
	inRect := ui.Rect{X: cx - inR, Y: cy - inR, W: inR * 2, H: inR * 2}
	if monochrome {
		p.Fill(inRect, monoBg, inR)
	} else {
		p.FillGradient(
			inRect,
			ui.LinearGradient{
				Stops: []ui.GradientStop{
					{Color: s.RGB(217, 139, 150), At: 0},
					{Color: s.RGB(184, 93, 112), At: 0.5},
					{Color: s.RGB(128, 55, 71), At: 1},
				},
				Angle: 180,
			},
			inR,
		)
	}
	// Drifting pink diamond outlines clipped inside the circular inner disc
	if !monochrome && rad >= 24 {
		scale := (rad * 2) / 1073.0
		strokeW := max(1.0, 7.2*scale)
		var clipCircle ui.Path
		const segs = 48
		for i := 0; i <= segs; i++ {
			ang := float64(i) / segs * 2 * math.Pi
			px := cx + float32(math.Cos(ang))*inR
			py := cy + float32(math.Sin(ang))*inR
			if i == 0 {
				clipCircle.MoveTo(px, py)
			} else {
				clipCircle.LineTo(px, py)
			}
		}
		clipCircle.Close()
		p.ClipPath(&clipCircle, func() {
			for _, copyOff := range []float32{0, 1073} {
				for _, d := range logoDiamonds {
					dy := d.cy - driftY + copyOff
					if dy+d.r < 0 || dy-d.r > 1073 {
						continue
					}
					dcx := cx - rad + d.cx*scale
					dcy := cy - rad + dy*scale
					dr := d.r * scale
					var path ui.Path
					path.MoveTo(dcx, dcy-dr)
					path.LineTo(dcx+dr, dcy)
					path.LineTo(dcx, dcy+dr)
					path.LineTo(dcx-dr, dcy)
					path.Close()
					p.StrokePath(&path, strokeW, s.RGBA(255, 196, 209, d.alpha))
				}
			}
		})
	}
}

// carminiumLogo renders the exact Project Carminium circular crimson emblem
// from web/logo.svg (outer white ring, crimson gradient, pink diamond lines,
// and exact central white music-note-in-C SVG path).
func carminiumLogo(size float32) ui.Element {
	return carminiumLogoStyled(size, false, s.Transparent, s.Transparent)
}

func carminiumLogoStyled(size float32, monochrome bool, monoBg, monoRing s.Color) ui.Element {
	return ui.ZStack().Style(s.Size(size), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Size(size)).Draw(func(p *ui.Painter, r ui.Rect) {
			cx := r.X + r.W/2
			cy := r.Y + r.H/2
			rad := min(r.W, r.H) / 2
			drawCarminiumDiscBackground(p, cx, cy, rad, 0, monochrome, monoBg, monoRing)
		})
		noteCol := s.Hex("#FFFFFF")
		if monochrome {
			noteCol = monoRing
		}
		ui.Icon(iconCarminiumNote).Style(s.Size(size), s.TextColor(noteCol))
	})
}

func visualIcon(name string) *ui.SVG {
	switch name {
	case "home", "discover":
		return iconDiscover
	case "explore":
		return iconExplore
	case "music":
		return iconMusic
	case "album":
		return iconAlbum
	case "artist":
		return iconArtist
	case "folder":
		return iconFolder
	case "history":
		return iconHistory
	case "heart":
		return iconHeart
	case "heartFilled", "heart-fill":
		return iconHeartFilled
	case "playlist":
		return iconPlaylist
	case "search":
		return iconSearch
	case "settings":
		return iconSettings
	case "about":
		return iconAbout
	case "play":
		return iconPlay
	case "pause":
		return iconPause
	case "previous":
		return iconPrevious
	case "next":
		return iconNext
	case "shuffle":
		return iconShuffle
	case "repeat":
		return iconRepeat
	case "repeatOne":
		return iconRepeatOne
	case "volume":
		return iconVolume
	case "queue":
		return iconQueue
	case "lyrics":
		return iconLyrics
	case "more":
		return iconMore
	case "moreVert":
		return iconMoreVert
	case "add":
		return iconAdd
	case "delete":
		return iconDelete
	case "check":
		return iconCheck
	case "chevron":
		return iconChevron
	case "error":
		return iconError
	case "loading":
		return iconLoading
	default:
		return nil
	}
}
