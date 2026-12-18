import Combobox from '@github/combobox-nav';
import {GET} from '../modules/fetch.ts';

type Result = {title: string; description: string; url: string};

export function workspaceResultURL(value: string): string {
  try {
    const url = new URL(value, window.location.href);
    if (!['http:', 'https:'].includes(url.protocol) || url.hostname !== window.location.hostname || url.username || url.password || url.pathname.startsWith('//')) return '';
    return `${url.pathname}${url.search}${url.hash}`;
  } catch {return ''}
}

export function workspaceQuery(value: string) {
  const text = value.normalize('NFKC').trim();
  const prefix = /^(>|repo:|issue:|org:)/i.exec(text)?.[1].toLowerCase() ?? '';
  const kinds: Record<string, string> = {'>': 'pages', 'repo:': 'repos', 'issue:': 'issues', 'org:': 'orgs'};
  return {prefix, kind: kinds[prefix] ?? '', query: text.slice(prefix.length).trim()};
}

export function workspaceJump(query: string, root: HTMLElement): Result | undefined {
  const route = /^#[1-9]\d{0,17}$/.test(query) ? 'issues' : /^![1-9]\d{0,17}$/.test(query) ? 'pulls' : /^[a-f\d]{7,64}$/i.test(query) ? 'commit' : '';
  if (!route) return;
  const item = root.querySelector<HTMLAnchorElement>(`[data-jump="${CSS.escape(route)}"]`);
  if (!item) return;
  const id = route === 'commit' ? query.toLowerCase() : query.slice(1);
  const repo = root.getAttribute('data-repo-jumps')!;
  return {title: query, description: `${repo} / ${route}`, url: `${repo}/${route}/${id}`};
}

export function initWorkspaceSearch(): void {
  const dialog = document.querySelector<HTMLDialogElement>('.workspace-search-dialog');
  const trigger = document.querySelector<HTMLInputElement>('[data-workspace-search]');
  if (!dialog || !trigger) return;
  document.body.append(dialog);
  trigger.setAttribute('aria-keyshortcuts', 'Control+k Meta+k');
  const input = dialog.querySelector<HTMLInputElement>('#workspace-search-input')!;
  const list = dialog.querySelector<HTMLElement>('[role="listbox"]')!;
  const status = dialog.querySelector<HTMLElement>('[role="status"]')!;
  const {appSubUrl} = window.config;
  const combo = new Combobox(input, list, {tabInsertsSuggestions: false, firstOptionSelectionMode: 'selected', scrollIntoViewOptions: {block: 'nearest'}});
  let controller: AbortController | undefined;
  let timer: ReturnType<typeof setTimeout>;
  let generation = 0;
  const normalize = (value: string) => value.normalize('NFKC').toLocaleLowerCase();
  function render(results: Result[]): void {
    combo.stop(); list.replaceChildren();
    for (const [index, result] of results.entries()) {
      const url = workspaceResultURL(result.url);
      if (!url) continue;
      const row = document.createElement('li'); row.id = `workspace-result-${index}`; row.role = 'option'; row.setAttribute('data-url', url);
      const title = document.createElement('strong'); title.textContent = result.title;
      const description = document.createElement('span'); description.textContent = result.description;
      row.append(title, description); list.append(row);
    }
    if (list.children.length) combo.start();
    status.textContent = list.children.length ? `${list.children.length} ${(dialog!).getAttribute('data-results')}` : (dialog!).getAttribute('data-empty')!;
  }
  function search(debounce = false): void {
    clearTimeout(timer);
    controller?.abort(); const current = ++generation; const signal = (controller = new AbortController()).signal;
    const {query, prefix, kind} = workspaceQuery(input.value);
    const encoded = encodeURIComponent(query);
    for (const button of dialog!.querySelectorAll('[data-scope]')) {
      button.setAttribute('aria-pressed', String(button.getAttribute('data-scope') === prefix));
    }
    const repo = document.querySelector<HTMLElement>('[data-repo-jumps]');
    const links = document.querySelectorAll<HTMLAnchorElement>('[data-repo-jumps] a, .repo-sidebar-nav a:not([target]), .workspace-nav a, .workspace-sidebar [data-workspace-org]');
    const staticResults: Result[] = [];
    if (!kind || kind === 'pages') {
      const jump = repo && workspaceJump(query, repo);
      if (jump) staticResults.push(jump);
      const paths = new Set<string>();
      for (const link of links) {
        const title = link.textContent.trim();
        const url = workspaceResultURL(link.href);
        const terms = `${title} ${link.getAttribute('data-jump') ?? ''} ${url.split('/').at(-1)}`;
        if (!title || !url || paths.has(url) || !normalize(terms).includes(normalize(query))) continue;
        paths.add(url);
        staticResults.push({title, description: repo && link.closest('[data-repo-jumps], .repo-sidebar-nav') ? repo.getAttribute('data-repo-jumps')! : dialog!.getAttribute('data-pages')!, url});
        if (staticResults.length >= (kind === 'pages' ? 50 : 8)) break;
      }
    }
    render(staticResults);
    dialog!.querySelector<HTMLAnchorElement>('[data-search-all]')!.href = `${appSubUrl}/explore/repos?q=${encoded}`;
    dialog!.querySelector<HTMLAnchorElement>('[data-search-code]')!.href = `${appSubUrl}/explore/code?q=${encoded}`;
    if (!query || kind === 'pages' || (staticResults[0]?.title === query && /^([#!]\d+|[a-f\d]{7,64})$/i.test(query))) return;
    status.textContent = (dialog!).getAttribute('data-loading')!;
    const run = () => fetchResults(current, signal, encoded, kind, staticResults);
    if (debounce) timer = setTimeout(run, 200);
    else run();
  }
  async function fetchResults(current: number, signal: AbortSignal, encoded: string, kind: string, staticResults: Result[]): Promise<void> {
    let failed = false;
    const results = Array.from(staticResults);
    try {
      const response = await GET(`${appSubUrl}/workspace/search?q=${encoded}${kind ? `&kind=${kind}` : ''}`, {signal, cache: 'no-store'});
      if (!response.ok) throw new Error('Search unavailable');
      const rows = await response.json();
      if (current !== generation || !dialog!.open || signal.aborted) return;
      if (!Array.isArray(rows)) throw new Error('Invalid search response');
      for (const row of rows) {
        if ((kind && row.kind !== kind) || typeof row.title !== 'string' || typeof row.url !== 'string' || !['repos', 'issues', 'orgs'].includes(row.kind)) continue;
        results.push({title: row.title, description: dialog!.getAttribute(`data-${row.kind}`)!, url: row.url});
      }
    } catch {
      if (current !== generation || signal.aborted || !dialog!.open) return;
      failed = true;
    }
    const seen = new Set<string>();
    render(results.filter((row) => {const url = workspaceResultURL(row.url); if (!url || seen.has(url)) return false; seen.add(url); return true}).slice(0, 30));
    if (failed) status.textContent = (dialog!).getAttribute('data-error')!;
  }
  function open(): void {
    if (document.querySelector('dialog[open]') && !dialog!.open) return;
    if (!dialog!.open) dialog!.showModal();
    input.focus(); input.select(); search();
  }
  for (const button of dialog.querySelectorAll('[data-scope]')) {
    button.addEventListener('click', () => {
      const prefix = button.getAttribute('data-scope')!;
      input.value = `${prefix}${prefix ? ' ' : ''}${workspaceQuery(input.value).query}`;
      clearTimeout(timer);
      input.focus();
      search();
    });
  }
  trigger.addEventListener('click', open);
  document.addEventListener('keydown', (event) => {
    if ((event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey && !event.isComposing && event.key.toLowerCase() === 'k') {
      event.preventDefault(); open();
    }
  }, {capture: true});
  input.addEventListener('input', () => search(true));
  list.addEventListener('combobox-commit', (event) => {
    const url = ((event.target as HTMLElement).closest<HTMLElement>('[data-url]')!).getAttribute('data-url')!;
    window.location.assign(url);
  });
  dialog.querySelector('[data-search-close]')!.addEventListener('click', () => dialog.close());
  dialog.addEventListener('keydown', (event) => {if (event.key === 'Escape') {event.preventDefault(); dialog.close()}}, {capture: true});
  dialog.addEventListener('close', () => {controller?.abort(); generation++; clearTimeout(timer); combo.stop()});
}
