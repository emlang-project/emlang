// Package serve runs the live-reload server of emlang diagram --serve.
//
// The server renders the diagram of one file and serves it as a full HTML
// page. A goroutine checks every 500 ms the modification time of the file
// and of the files it imported at the last good render, and renders it
// again when one of them changes. The import set is computed again on
// each render, since an edit may add or remove an import. The page asks /hash for the hash of
// the current HTML every second and reloads when it differs. Polling on
// both sides keeps the package on the standard library alone.
//
// A file that fails to parse keeps the last good diagram on screen. It is
// rendered again on every check, since an editor may still be writing it,
// but each error is printed on stderr only once. Ctrl+C shuts the server
// down.
//
// Unless diagram.serve.minimap is false, the page also shows a minimap in
// its top right corner. A script draws one box per element in a canvas, with the
// position the browser gave the element and its background color, so the
// colors set in diagram.css show up too. The page holds the diagram only
// once, so its ids and anchor names stay unique. The minimap is drawn
// again on scroll, on resize (browser zoom included) and when the body
// changes size. It is hidden while the whole diagram fits in the window.
package serve
