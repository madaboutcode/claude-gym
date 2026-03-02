// ---------- State ----------
let allSections = [];       // flat list of { id, title, level, file, html, parent }
let sectionTree = [];       // nested tree
let zoomStack = [];         // breadcrumb path: [sectionId, ...]
let fileContents = {};      // file -> raw markdown
let expandedSet = new Set(); // track expanded sections (persists across renders)
let fileInfo = {};          // file -> { componentName, sourceRef }

// Folder state
let folders = [];           // [{name, files}] — parsed from manifest [Section] headers
let activeFolder = null;    // null = home screen, string = folder name

// Unresolved link tracking: href -> { href, fromFile, linkText, clickCount }
let unresolvedLinks = new Map();

// ---------- Config ----------
const params = new URLSearchParams(location.search);
const fileList = params.get('files')
  ? params.get('files').split(',').map(f => f.trim())
  : null;

// ---------- Folder manifest parsing ----------
function parseFolderManifest(text) {
  const lines = text.trim().split('\n').map(l => l.trim()).filter(Boolean);
  const groups = [];
  let current = null;

  for (const line of lines) {
    if (line.startsWith('[') && line.endsWith(']')) {
      current = { name: line.slice(1, -1), files: [] };
      groups.push(current);
    } else {
      if (!current) {
        current = { name: null, files: [] };
        groups.push(current);
      }
      current.files.push(line);
    }
  }
  return groups;
}

// ---------- Init ----------
async function init() {
  let files = fileList;

  if (!files) {
    try {
      const resp = await fetch('docs/manifest.txt');
      if (resp.ok) {
        const text = await resp.text();
        folders = parseFolderManifest(text);
        files = folders.flatMap(f => f.files);
        // Only enable folder UI if there are 2+ named folders
        const namedFolders = folders.filter(f => f.name !== null);
        if (namedFolders.length < 2) {
          folders = [];
        }
      }
    } catch (e) {}
  }

  if (!files) {
    document.getElementById('content').innerHTML =
      '<p>No files specified. Use <code>?files=docs/a.md,docs/b.md</code> or create <code>docs/manifest.txt</code></p>';
    return;
  }

  for (const file of files) {
    try {
      const resp = await fetch(file);
      if (resp.ok) {
        fileContents[file] = await resp.text();
      }
    } catch (e) {
      console.warn(`Failed to load ${file}:`, e);
    }
  }

  parseAllFiles();
  buildTree();

  // Restore folder from URL
  if (folders.length > 0) {
    const folderParam = params.get('folder');
    if (folderParam && folders.find(f => f.name === folderParam)) {
      activeFolder = folderParam;
    }
  }

  // Restore zoom from URL hash
  if (location.hash) {
    const id = location.hash.slice(1);
    const sec = findSectionInTree(id, sectionTree);
    if (sec) zoomInto(id);
    else render();
  } else {
    render();
  }

  // Keep zoom in sync with browser back/forward
  window.addEventListener('hashchange', () => {
    const id = location.hash.slice(1);
    if (!id) {
      zoomStack = [];
      render();
    } else {
      const sec = findSectionInTree(id, sectionTree);
      if (sec) zoomInto(id, /* pushState= */ false);
    }
  });

  // Keep folder in sync with browser back/forward
  window.addEventListener('popstate', () => {
    const p = new URLSearchParams(location.search);
    const folderParam = p.get('folder');
    if (folders.length > 0) {
      activeFolder = (folderParam && folders.find(f => f.name === folderParam))
        ? folderParam
        : null;
    }
    render();
  });
}

// ---------- Front matter ----------
function parseFrontMatter(md) {
  // Expects --- block at very top of file
  if (!md.startsWith('---')) return { meta: {}, body: md };

  const end = md.indexOf('\n---', 3);
  if (end === -1) return { meta: {}, body: md };

  const block = md.slice(3, end).trim();
  const body  = md.slice(end + 4).trimStart();

  // Parse simple key: value lines (no nested YAML)
  const meta = {};
  for (const line of block.split('\n')) {
    const colon = line.indexOf(':');
    if (colon === -1) continue;
    const key = line.slice(0, colon).trim();
    const val = line.slice(colon + 1).trim();
    if (key) meta[key] = val;
  }

  return { meta, body };
}

// ---------- Parse ----------
function parseAllFiles() {
  allSections = [];
  fileInfo = {};

  for (const [file, rawMd] of Object.entries(fileContents)) {
    const { meta, body } = parseFrontMatter(rawMd);

    // Store front matter immediately so renderEmbed can use it
    fileInfo[file] = { meta, file, componentName: null };

    const tokens = marked.lexer(body);
    const commonLinks = tokens.links || {};
    let currentSection = null;

    for (const token of tokens) {
      if (token.type === 'heading') {
        const id = makeId(file, token.text);
        currentSection = {
          id,
          title: token.text,
          level: token.depth,
          file,
          tokens: [],
          parent: null,
        };
        currentSection.tokens.links = commonLinks;
        allSections.push(currentSection);
      } else {
        if (!currentSection) {
          currentSection = {
            id: makeId(file, '_intro'),
            title: '(intro)',
            level: 1,
            file,
            tokens: [],
            parent: null,
          };
          currentSection.tokens.links = commonLinks;
          allSections.push(currentSection);
        }
        currentSection.tokens.push(token);
      }
    }
  }

  for (const sec of allSections) {
    sec.html = marked.parser(sec.tokens);
    sec.html = rewriteLinks(sec.html, sec.file);
  }

  // Resolve component name: front matter `component:` wins, then H1, then filename
  for (const [file] of Object.entries(fileContents)) {
    const h1 = allSections.find(s => s.file === file && s.level === 1);
    const info = fileInfo[file];
    info.componentName = info.meta.component
      || (h1 ? h1.title : file.replace(/^docs\//, '').replace(/\.md$/, ''));
  }
  
  // Clear expanded set on full re-parse to prevent ghost state
  expandedSet.clear();
}

function makeId(file, title) {
  const slug = title.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/(^-|-$)/g, '');
  const fileBase = file.replace(/^docs\//, '').replace(/\.md$/, '');
  return `${fileBase}--${slug}`;
}

function slugify(text) {
  return text.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/(^-|-$)/g, '');
}

function canonicalize(text) {
  if (!text) return '';
  return text.toLowerCase().replace(/[^a-z0-9]/g, '');
}

function rewriteLinks(html, currentFile) {
  return html.replace(/<a href="([^"]*)">(.*?)<\/a>/g, (match, href, linkText) => {
    // External links — leave alone
    if (href.startsWith('http://') || href.startsWith('https://')) {
      return `<a class="ext-link" href="${href}" target="_blank">${linkText}</a>`;
    }

    // Internal link — resolve to a section ID for inline embedding
    const resolved = resolveHref(href, currentFile);
    if (resolved) {
      const uid = 'embed-' + Math.random().toString(36).slice(2, 10);
      return `<a class="ref-link" href="#" onclick="toggleEmbed('${resolved}', '${uid}', this); return false;">${linkText}</a><span id="${uid}"></span>`;
    }

    // Unresolved — style it amber, log on click
    const safeHref = href.replace(/'/g, "\\'");
    const safeText = linkText.replace(/'/g, "\\'");
    const safeFrom = currentFile.replace(/'/g, "\\'");
    
    // Suggest a filename if missing
    let suggestedFile = href.split('#')[0];
    if (suggestedFile && !suggestedFile.endsWith('.md')) suggestedFile += '.md';
    if (!suggestedFile) suggestedFile = 'new-file.md';
    const safeSuggested = suggestedFile.replace(/'/g, "\\'");

    return `<a class="unresolved-link" href="#" onclick="trackUnresolvedClick('${safeHref}', '${safeFrom}', '${safeText}', '${safeSuggested}', this); return false;" title="unresolved: ${href}">${linkText}</a>`;
  });
}

function resolveHref(href, currentFile) {
  let file = null;
  let heading = null;

  if (href.includes('#')) {
    const parts = href.split('#');
    file = parts[0] || null;
    heading = parts[1];
  } else {
    file = href;
  }

  if (file) {
    // Handle relative paths from subdirectories (e.g. ../execution-manager.md)
    if (!file.startsWith('docs/')) {
      // Resolve relative to current file's directory
      const dir = currentFile.substring(0, currentFile.lastIndexOf('/') + 1);
      const resolved = dir + file;
      // Normalise .. segments simply
      file = resolved.replace(/[^/]+\/\.\.\//g, '').replace(/^\.\//, '');
      if (!file.startsWith('docs/')) {
        file = 'docs/' + file;
      }
    }
    // Strip .md extension for more lenient matching
    file = file.replace(/\.md$/, '');
  }
  if (!file) {
    file = currentFile.replace(/\.md$/, '');
  }

  // Normalize anchor: underscores and hyphens are equivalent, and case-insensitive
  const normalizedHeading = heading ? heading.toLowerCase().replace(/_/g, '-') : null;
  const canonHeading = canonicalize(heading);

  for (const sec of allSections) {
    const secFile = sec.file.replace(/\.md$/, '');
    const secSlug = slugify(sec.title);
    const secCanon = canonicalize(sec.title);
    if (normalizedHeading) {
      if (secFile === file && (secSlug === normalizedHeading || secCanon === canonHeading)) {
        return sec.id;
      }
    } else {
      if (secFile === file) {
        return sec.id;
      }
    }
  }
  return null;
}

// ---------- Tree building ----------
function buildTree() {
  sectionTree = [];
  const stack = [];

  for (const sec of allSections) {
    const node = { ...sec, children: [] };

    while (stack.length > 0) {
      const top = stack[stack.length - 1];
      if (top.level < sec.level && top.file === sec.file) {
        break;
      }
      stack.pop();
    }

    if (stack.length > 0) {
      const parent = stack[stack.length - 1];
      parent.children.push(node);
      node.parent = parent.id;
    } else {
      sectionTree.push(node);
    }

    stack.push(node);
  }
}

// ---------- Folder navigation ----------
function enterFolder(name) {
  activeFolder = name;
  zoomStack = [];
  const url = new URL(location.href);
  url.searchParams.set('folder', name);
  url.hash = '';
  history.pushState(null, '', url);
  render();
  window.scrollTo(0, 0);
}

function exitToHome() {
  activeFolder = null;
  zoomStack = [];
  const url = new URL(location.href);
  url.searchParams.delete('folder');
  url.hash = '';
  history.pushState(null, '', url);
  render();
  window.scrollTo(0, 0);
}

function renderFolderHome(content, breadcrumb) {
  breadcrumb.innerHTML = '<span style="color: var(--text-dim)">home</span>';

  let html = '<div class="folder-grid">';
  for (const folder of folders) {
    if (!folder.name) continue;
    const folderSections = sectionTree.filter(s => folder.files.includes(s.file));
    const totalSections = countSectionsDeep(folderSections);
    const safeName = folder.name.replace(/'/g, "\\'");
    html += `<div class="folder-card" onclick="enterFolder('${safeName}')">
      <div class="folder-name">${folder.name}</div>
      <div class="folder-meta">${folder.files.length} file${folder.files.length !== 1 ? 's' : ''} &middot; ${totalSections} sections</div>
    </div>`;
  }
  html += '</div>';
  content.innerHTML = html;
}

function countSectionsDeep(nodes) {
  let count = 0;
  for (const node of nodes) {
    count += 1;
    if (node.children) count += countSectionsDeep(node.children);
  }
  return count;
}

// ---------- Render ----------
function render() {
  const content = document.getElementById('content');
  const breadcrumb = document.getElementById('breadcrumb');

  // Folder home screen
  if (folders.length > 0 && activeFolder === null) {
    renderFolderHome(content, breadcrumb);
    renderSidebar([]);
    return;
  }

  // Determine which top-level sections to show
  let rootSections = sectionTree;
  if (activeFolder !== null && folders.length > 0) {
    const folder = folders.find(f => f.name === activeFolder);
    if (folder) {
      rootSections = sectionTree.filter(s => folder.files.includes(s.file));
    }
  }

  let sections = rootSections;
  let zoomTarget = null;

  if (zoomStack.length > 0) {
    zoomTarget = findSection(zoomStack[zoomStack.length - 1]);
    if (zoomTarget) {
      sections = zoomTarget.children || [];
    }
  }

  renderSidebar(sections, zoomTarget);

  // Breadcrumb
  let crumbs = '';
  if (folders.length > 0) {
    crumbs += `<a onclick="exitToHome()">home</a>`;
    if (activeFolder !== null) {
      crumbs += ` <span>/</span> <a onclick="zoomTo(null)">${activeFolder}</a>`;
    }
  } else {
    crumbs += `<a onclick="zoomTo(null)">root</a>`;
  }
  for (let i = 0; i < zoomStack.length; i++) {
    const sec = findSection(zoomStack[i]);
    if (sec) {
      crumbs += ` <span>/</span> <a onclick="zoomTo('${sec.id}')">${sec.title}</a>`;
    }
  }
  breadcrumb.innerHTML = crumbs;

  // Content
  let html = '';

  if (zoomTarget) {
    const safeFile = zoomTarget.file.replace(/'/g, "\\'");
    html += `<div class="zoom-title">${zoomTarget.title}<span class="zoom-info-btn" onmouseenter="showTooltip(this,'${safeFile}')" onmouseleave="hideTooltip()">\u24D8</span></div>`;
    if (zoomTarget.html && zoomTarget.html.trim()) {
      html += `<div class="section-body">${zoomTarget.html}</div>`;
    }
  }

  const byFile = new Map();
  for (const sec of sections) {
    const list = byFile.get(sec.file) || [];
    list.push(sec);
    byFile.set(sec.file, list);
  }

  if (!zoomTarget && byFile.size > 1) {
    for (const [file, secs] of byFile) {
      const info = fileInfo[file] || {};
      const label = info.componentName || file.replace(/^docs\//, '').replace(/\.md$/, '');
      html += `<div class="file-header">${label}</div>`;
      for (const sec of secs) {
        html += renderSection(sec);
      }
    }
  } else {
    for (const sec of sections) {
      html += renderSection(sec);
    }
  }

  content.innerHTML = html || '<p style="color: var(--text-dim)">No sections to show.</p>';
}

function renderSection(node) {
  const hasChildren = node.children && node.children.length > 0;
  const hasContent = node.html && node.html.trim();
  const canExpand = hasChildren || hasContent;
  const isExpanded = expandedSet.has(node.id);

  let html = `<div class="section" data-id="${node.id}">`;

  html += `<div class="section-header${isExpanded ? ' expanded' : ''}" onclick="toggleSection('${node.id}', this)">`;
  html += `<span class="toggle">${canExpand ? '\u25B6' : '\u00A0'}</span>`;
  html += `<span class="title">${node.title}</span>`;

  if (canExpand) {
    html += `<span class="zoom-btn" onclick="event.stopPropagation(); zoomInto('${node.id}')" title="Focus View">\u2197</span>`;
  }

  html += `</div>`;

  if (canExpand) {
    html += `<div class="section-body${isExpanded ? ' visible' : ''}" id="body-${node.id}">`;
    if (hasContent) {
      html += node.html;
    }
    if (hasChildren) {
      for (const child of node.children) {
        html += renderSection(child);
      }
    }
    html += `</div>`;
  }

  html += `</div>`;
  return html;
}

// ---------- Inline embed (the key feature) ----------
function toggleEmbed(sectionId, uid, linkEl) {
  const container = document.getElementById(uid);
  if (!container) return;

  // If already embedded, remove it (toggle off)
  if (container.querySelector('.inline-embed')) {
    container.innerHTML = '';
    return;
  }

  // Find the target section
  const target = findSection(sectionId);
  if (!target) {
    container.innerHTML = '<span style="color: var(--accent); font-size: 12px;"> [not found]</span>';
    return;
  }

  // Build the inline embed
  container.innerHTML = renderEmbed(target, new Set());
}

function renderEmbed(node, visited) {
  // Prevent infinite recursion (A references B references A)
  if (visited.has(node.id)) {
    return `<div class="inline-embed"><div class="section-header"><span class="toggle">\u00A0</span><span class="title" style="color: var(--text-dim); font-style: italic;">${node.title} (circular ref)</span></div></div>`;
  }
  visited = new Set(visited);
  visited.add(node.id);

  const hasChildren = node.children && node.children.length > 0;
  const hasContent = node.html && node.html.trim();
  const canExpand = hasChildren || hasContent;
  const info = fileInfo[node.file] || {};
  const componentName = info.componentName || node.file.replace(/^docs\//, '').replace(/\.md$/, '');
  const embedId = 'emb-' + node.id + '-' + Math.random().toString(36).slice(2, 6);

  let html = `<div class="inline-embed">`;

  html += `<div class="section-header" onclick="toggleEmbedBody('${embedId}', this)">`;
  html += `<span class="toggle">\u25B6</span>`;
  html += `<span class="title">${node.title}</span>`;
  html += `<span class="info-btn" onclick="event.stopPropagation()" onmouseenter="showTooltip(this,'${node.file.replace(/'/g, "\\'")}')" onmouseleave="hideTooltip()">\u24D8</span>`;
  html += `<span class="zoom-btn" onclick="event.stopPropagation(); zoomInto('${node.id}')" title="Focus View">\u2197</span>`;
  html += `<span class="embed-source">${componentName}</span>`;
  html += `</div>`;


  if (canExpand) {
    let contentHtml = node.html || '';

    html += `<div class="section-body" id="${embedId}">`;
    if (hasContent) {
      html += contentHtml;
    }
    if (hasChildren) {
      for (const child of node.children) {
        html += renderEmbedChild(child, visited);
      }
    }
    html += `</div>`;
  }

  html += `</div>`;
  return html;
}

function renderEmbedChild(node, visited) {
  const hasChildren = node.children && node.children.length > 0;
  const hasContent = node.html && node.html.trim();
  const canExpand = hasChildren || hasContent;
  const embedId = 'emb-' + node.id + '-' + Math.random().toString(36).slice(2, 6);

  let html = `<div class="section" data-id="${node.id}">`;

  html += `<div class="section-header" onclick="toggleEmbedBody('${embedId}', this)">`;
  html += `<span class="toggle">${canExpand ? '\u25B6' : '\u00A0'}</span>`;
  html += `<span class="title">${node.title}</span>`;
  html += `</div>`;

  if (canExpand) {
    html += `<div class="section-body" id="${embedId}">`;
    if (hasContent) html += node.html;
    if (hasChildren) {
      for (const child of node.children) {
        html += renderEmbedChild(child, visited);
      }
    }
    html += `</div>`;
  }

  html += `</div>`;
  return html;
}

function toggleEmbedBody(embedId, headerEl) {
  const body = document.getElementById(embedId);
  if (!body) return;

  const isVisible = body.classList.contains('visible');
  if (isVisible) {
    body.classList.remove('visible');
    headerEl.classList.remove('expanded');
  } else {
    body.classList.add('visible');
    headerEl.classList.add('expanded');
  }
}

// ---------- Interaction ----------
function toggleSection(id, headerEl) {
  const body = document.getElementById(`body-${id}`);
  if (!body) return;

  const isVisible = body.classList.contains('visible');

  if (isVisible) {
    body.classList.remove('visible');
    headerEl.classList.remove('expanded');
    expandedSet.delete(id);
  } else {
    body.classList.add('visible');
    headerEl.classList.add('expanded');
    expandedSet.add(id);
  }
}

function zoomInto(id, pushState = true) {
  const path = [];
  let current = findSectionInTree(id, sectionTree);
  if (!current) return;

  path.push(id);
  let parentId = current.parent;
  while (parentId) {
    path.unshift(parentId);
    const parent = findSectionInTree(parentId, sectionTree);
    if (parent) parentId = parent.parent;
    else break;
  }

  zoomStack = path;
  if (pushState) history.pushState(null, '', '#' + id);
  render();
  window.scrollTo(0, 0);
}

function zoomTo(id) {
  if (id === null) {
    zoomStack = [];
    history.pushState(null, '', location.pathname + location.search);
  } else {
    const idx = zoomStack.indexOf(id);
    if (idx >= 0) {
      zoomStack = zoomStack.slice(0, idx + 1);
      history.pushState(null, '', '#' + id);
    }
  }
  render();
  window.scrollTo(0, 0);
}

function findSection(id) {
  return findSectionInTree(id, sectionTree);
}

function findSectionInTree(id, nodes) {
  for (const node of nodes) {
    if (node.id === id) return node;
    if (node.children) {
      const found = findSectionInTree(id, node.children);
      if (found) return found;
    }
  }
  return null;
}

// ---------- Unresolved link tracking ----------
function trackUnresolvedClick(href, fromFile, linkText, suggestedFile, element) {
  const entry = unresolvedLinks.get(href) || { href, fromFile, linkText, suggestedFile, clickCount: 0 };
  entry.clickCount += 1;
  unresolvedLinks.set(href, entry);
  
  // 1. Update panel immediately to ensure basket is visible (display: block)
  // so we can get its real coordinates.
  updateUnresolvedPanel();

  // 2. Animation: "Fall" to basket
  if (element) {
    const rect = element.getBoundingClientRect();
    const basket = document.querySelector('.basket-icon');
    const basketRect = basket.getBoundingClientRect();
    
    const falling = document.createElement('div');
    falling.className = 'falling-link';
    falling.textContent = linkText;
    falling.style.left = rect.left + 'px';
    falling.style.top = rect.top + 'px';
    
    // Calculate distance to travel
    const dx = basketRect.left - rect.left + 10;
    const dy = basketRect.top - rect.top + 10;
    falling.style.setProperty('--dx', `${dx}px`);
    falling.style.setProperty('--dy', `${dy}px`);
    
    document.body.appendChild(falling);
    
    // Trigger basket "bump" when it arrives
    setTimeout(() => {
      basket.classList.add('bump');
      setTimeout(() => basket.classList.remove('bump'), 400);
      falling.remove();
    }, 600);
  }
}

function updateUnresolvedPanel() {
  const basket = document.getElementById('unresolved-basket');
  const countEl = document.getElementById('unresolved-count');
  const listEl = document.getElementById('unresolved-list');

  const items = [...unresolvedLinks.values()];
  if (items.length === 0) {
    basket.classList.remove('has-items');
    const body = document.getElementById('unresolved-body');
    if (body) body.classList.remove('open');
    return;
  }

  basket.classList.add('has-items');
  countEl.textContent = items.length;

  items.sort((a, b) => b.clickCount - a.clickCount || a.href.localeCompare(b.href));

  listEl.innerHTML = items.map(item => `
    <div class="unresolved-item">
      <span class="href">${item.href} ${item.clickCount > 1 ? `<small>(${item.clickCount}x)</small>` : ''}</span>
      <span class="from">from: ${item.fromFile}</span>
    </div>`).join('');
}

function toggleUnresolvedBody() {
  const body = document.getElementById('unresolved-body');
  if (body) {
    body.classList.toggle('open');
  }
}

function clearUnresolved() {
  unresolvedLinks.clear();
  updateUnresolvedPanel();
}

function copyGeneratePrompt() {
  const items = [...unresolvedLinks.values()];
  if (items.length === 0) return;

  const lines = items.map(item => {
    const fileHint = item.suggestedFile ? ` (target: \`${item.suggestedFile}\`)` : '';
    return `- \`${item.href}\`${fileHint} (linked as "${item.linkText}" from \`${item.fromFile}\`)${item.clickCount > 0 ? ` — clicked ${item.clickCount}x` : ''}`;
  }).join('\n');

  const prompt = `The following links in the design viewer at \`tools/design-viewer/docs/\` are unresolved — the target sections don't exist yet. Please generate the missing markdown docs for them:\n\n${lines}\n\nEach file should follow the same format as the existing docs: H1 for the component, H2 for each function/section, prose pseudocode body, markdown links to cross-reference other sections.`;

  navigator.clipboard.writeText(prompt).then(() => {
    const btn = document.querySelector('.panel-btn.copy');
    const orig = btn.textContent;
    btn.textContent = 'copied!';
    setTimeout(() => btn.textContent = orig, 1500);
  });

  console.log('[unresolved] generate prompt:\n\n' + prompt);
}

// ---------- Rich tooltip ----------
let tooltipTimeout = null;

function showTooltip(anchorEl, file) {
  if (tooltipTimeout) {
    clearTimeout(tooltipTimeout);
    tooltipTimeout = null;
  }

  const info = fileInfo[file] || {};
  const meta = info.meta || {};
  const componentName = info.componentName || file.replace(/^docs\//, '').replace(/\.md$/, '');

  const tooltip = document.getElementById('info-tooltip');
  tooltip.querySelector('.info-tooltip-name').textContent = componentName;

  const rows = tooltip.querySelector('.info-tooltip-rows');
  const entries = [['doc', file], ...Object.entries(meta)];
  rows.innerHTML = entries.map(([k, v]) => `
    <div class="info-tooltip-row">
      <span class="tt-key">${k}</span>
      <span class="tt-val">${v}</span>
    </div>`).join('');

  // Position near the anchor element
  const rect = anchorEl.getBoundingClientRect();
  tooltip.style.left = Math.min(rect.left, window.innerWidth - 380) + 'px';
  tooltip.style.top  = (rect.bottom + 2) + 'px'; // Reduced gap
  tooltip.classList.add('visible');

  // Allow hovering the tooltip itself
  tooltip.onmouseenter = () => {
    if (tooltipTimeout) {
      clearTimeout(tooltipTimeout);
      tooltipTimeout = null;
    }
  };
  tooltip.onmouseleave = hideTooltip;
}

function hideTooltip() {
  if (tooltipTimeout) clearTimeout(tooltipTimeout);
  tooltipTimeout = setTimeout(() => {
    document.getElementById('info-tooltip').classList.remove('visible');
    tooltipTimeout = null;
  }, 200);
}

function renderSidebar(sections, zoomTarget) {

  const nav = document.getElementById('nav-list');
  const dotNav = document.getElementById('dot-nav');
  if (!nav) return;

  let html = '';
  let dotsHtml = '';
  
  // If we have a zoom target, it's the root of our current view
  if (zoomTarget) {
    html += `<a class="nav-item active" onclick="zoomTo('${zoomTarget.id}')">${zoomTarget.title}</a>`;
    dotsHtml += `<div class="dot active" title="${zoomTarget.title}" onclick="scrollToSection('${zoomTarget.id}')"></div>`;
    if (sections && sections.length > 0) {
      for (const sec of sections) {
        html += `<a class="nav-item sub" onclick="scrollToSection('${sec.id}')">${sec.title}</a>`;
        dotsHtml += `<div class="dot" id="dot-${sec.id}" title="${sec.title}" onclick="scrollToSection('${sec.id}')"></div>`;
      }
    }
  } else {
    // Top-level sections grouped by file if multiple files
    const byFile = new Map();
    for (const sec of sections) {
      const list = byFile.get(sec.file) || [];
      list.push(sec);
      byFile.set(sec.file, list);
    }

    if (byFile.size > 1) {
      for (const [file, secs] of byFile) {
        const info = fileInfo[file] || {};
        const label = info.componentName || file.replace(/^docs\//, '').replace(/\.md$/, '');
        html += `<div class="sidebar-header" style="margin-top: 24px; margin-bottom: 12px;">${label}</div>`;
        for (const sec of secs) {
          html += `<a class="nav-item" onclick="scrollToSection('${sec.id}')">${sec.title}</a>`;
          dotsHtml += `<div class="dot" id="dot-${sec.id}" title="${sec.title}" onclick="scrollToSection('${sec.id}')"></div>`;
        }
      }
    } else {
      for (const sec of sections) {
        html += `<a class="nav-item" onclick="scrollToSection('${sec.id}')">${sec.title}</a>`;
        dotsHtml += `<div class="dot" id="dot-${sec.id}" title="${sec.title}" onclick="scrollToSection('${sec.id}')"></div>`;
      }
    }
  }

  nav.innerHTML = html || '<div class="nav-item" style="opacity: 0.5;">No items</div>';
  dotNav.innerHTML = dotsHtml;

  // Add scroll listener for Scroll Spy
  const container = document.getElementById('main-container');
  container.onscroll = () => {
    const scrollPos = container.scrollTop + 100;
    const allDots = dotNav.querySelectorAll('.dot');
    
    sections.forEach(sec => {
      const el = document.querySelector(`.section[data-id="${sec.id}"]`);
      if (el) {
        const dot = document.getElementById(`dot-${sec.id}`);
        if (dot) {
          if (el.offsetTop <= scrollPos && (el.offsetTop + el.offsetHeight) > scrollPos) {
            dot.classList.add('active');
          } else {
            dot.classList.remove('active');
          }
        }
      }
    });
  };
}

function scrollToSection(id) {
  const el = document.querySelector(`.section[data-id="${id}"]`);
  if (el) {
    el.scrollIntoView({ behavior: 'smooth', block: 'start' });
    // Expand it if it's not
    if (!expandedSet.has(id)) {
      const header = el.querySelector('.section-header');
      if (header) toggleSection(id, header);
    }
  }
}

// ---------- Start ----------
init();
