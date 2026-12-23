/**
 * Indirection for the browser-git clone used by `projectFolderClone`.
 *
 * The library build rewrites a dynamic `import()` into a static namespace
 * import when the target is statically imported anywhere in the package
 * graph (the `views` entry imports `browserGit` directly), which would drag
 * isomorphic-git into the shared chunk every entry loads. This wrapper is
 * imported only dynamically, so it stays a separate lazy chunk and the
 * `browserGit` stack loads on demand.
 */
export { gitClone } from './browserGit';
