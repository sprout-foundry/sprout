// Package slice holds the page-slicer browser test: a rendered page is
// sliced, the mockup/slice.Result is rebuilt into one HTML document, and
// the rebuilt document's visible text is compared with the original's.
// The slicer itself is mockup/slice; this package only pins the contract
// end to end.
package slice
