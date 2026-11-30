// Package loader reads an Emlang document and the files it imports, and
// assembles them into a single ast.Document.
//
// It follows the processing order of the spec (Processing). The main
// document is parsed, then each path under imports is resolved against
// the directory of the file that lists it, read, and parsed on its own.
// The loader then resolves that file's own imports the same way. The
// slices of every file join the YAML document of the main file that
// imports them, so the linter and the diagram see one document, as if it
// had been written in a single file.
//
// Each YAML document of the main file has its own import set (the spec,
// Imported Files). The import set is walked depth first: the local slices
// of a file come first, then, for each path in order, the slices of that
// file followed by those of its own imports (Slice Order). A file
// already in the set is skipped, so it takes the place of its first
// appearance (Same File Imported Twice). A file that is still on the walk
// path when it is reached again closes a cycle, which is an error
// (Imported Files).
//
// Two paths name the same file when they are equal after path.Clean
// (Same File Imported Twice). Names are slash-separated whatever the OS,
// and case and symbolic links are kept as they are. The caller chooses
// the names: the CLI passes absolute paths, so that two spellings of a
// file seen from two directories give the same name, and shows them
// relative to the current directory through Loader.Name.
//
// An imported file holds at most one YAML document, and an empty file
// adds nothing (Imported Files). It is still part of the import set, so
// diagram --serve watches it. A slice name is defined once in an import
// set (Slice Names). The comment above an imported document is not kept:
// its slices join a document that has its own comment.
//
// The timelines of every file join the same YAML document, in the same
// order as the slices, and a timeline name is defined once in an import
// set (Timelines). A timeline names only slices of its own file and of
// the files that file imports, directly or not, so that each file stays
// valid on its own. The walk skips a file it has already read, so that
// scope is computed after the walk, from the imports of each file. A
// slice out of scope is a KindParse error: the file that names it is not
// a valid document.
//
// On the OS file system, the loader reads only regular files of at most
// MaxFileSize bytes. A path with enough .. names any file, and the model
// may come from someone else: a device or a FIFO would make the read
// never end. Imports are not confined to a directory, so the CLI
// documents that it reads every file a model imports.
//
// Each error is an *Error. It names the file and the line at fault, not a
// position in the assembled document, and the chain of imports that leads
// to that file (Processing).
package loader
