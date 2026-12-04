import { afterEach, describe, expect, it } from 'vitest';
import { getGitDir, projectFolderPathInGitDir, setGitRepoSelection } from './gitRepoSelection';
import { setProjectFolderCwd } from './projectFolderCwd';

afterEach(() => {
  setGitRepoSelection('');
  setProjectFolderCwd('');
});

describe('gitRepoSelection', () => {
  it('prefixes the open repository onto the paths git reports', () => {
    setGitRepoSelection('shop');
    expect(getGitDir()).toBe('shop');
    expect(projectFolderPathInGitDir('src/menu.ts')).toBe('shop/src/menu.ts');
  });

  // Git reports paths from its repository's top, not from a working folder
  // inside it, so a working folder adds no prefix.
  it('leaves paths alone when only a working folder is set', () => {
    setProjectFolderCwd('sub');
    expect(getGitDir()).toBe('sub');
    expect(projectFolderPathInGitDir('sub/file.ts')).toBe('sub/file.ts');
  });
});
