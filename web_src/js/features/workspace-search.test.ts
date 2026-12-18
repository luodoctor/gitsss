import {workspaceJump, workspaceQuery, workspaceResultURL} from './workspace-search.ts';

test('global search only navigates same-host HTTP paths, preserving aliases', () => {
  const host = window.location.hostname;
  expect(workspaceResultURL('/engineering/demo')).toBe('/engineering/demo');
  expect(workspaceResultURL(`http://${host}:5030/engineering/demo/issues/1?q=a`)).toBe('/engineering/demo/issues/1?q=a');
  expect(workspaceResultURL('https://external.example.com/secret')).toBe('');
  // eslint-disable-next-line no-script-url
  expect(workspaceResultURL('javascript:alert(1)')).toBe('');
  expect(workspaceResultURL(`http://user:password@${host}/`)).toBe('');
});

test('workspace scope prefixes preserve ordinary text', () => {
  expect(workspaceQuery(' ＲＥＰＯ： demo ')).toEqual({prefix: 'repo:', kind: 'repos', query: 'demo'});
  expect(workspaceQuery('> branches').kind).toBe('pages');
  expect(workspaceQuery('issue:bug').kind).toBe('issues');
  expect(workspaceQuery('org:tools').kind).toBe('orgs');
  expect(workspaceQuery('fix: bug').query).toBe('fix: bug');
});

test('repository jumps require an available unit and valid identifiers', () => {
  const root = document.createElement('div');
  root.setAttribute('data-repo-jumps', '/sub/org/project');
  root.innerHTML = '<a data-jump="issues"></a><a data-jump="commit"></a>';
  expect(workspaceJump('#12', root)!.url).toBe('/sub/org/project/issues/12');
  expect(workspaceJump('AB12DEF', root)!.url).toBe('/sub/org/project/commit/ab12def');
  expect(workspaceJump('!14', root)).toBeUndefined();
  expect(workspaceJump('#1/other', root)).toBeUndefined();
  expect(workspaceResultURL('/path/..//example.org')).toBe('');
});
