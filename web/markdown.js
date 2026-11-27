'use strict';

const markdownFence = /^ {0,3}(`{3,}|~{3,})(.*)$/;
const markdownHeading = /^ {0,3}(#{1,6})(?:[ \t]+(.*)|$)/;
const markdownQuote = /^ {0,3}>[ \t]?(.*)$/;
const markdownListItem = /^( {0,3})([-+*]|\d{1,9}[.)])(?:([ \t]+)(.*)|$)/;
const markdownRule = /^ {0,3}(?:(?:\*[ \t]*){3,}|(?:-[ \t]*){3,}|(?:_[ \t]*){3,})$/;
const markdownIndent = /^(?: {4}|\t)/;
const markdownUnderline = /^ {0,3}(=+|-+)[ \t]*$/;
const markdownInline = /\\(?<escaped>[!-\/:-@\[-`{-~])|(?<ticks>`+)|(?<image>!?)\[(?<label>[^\[\]\n]*)\]\((?<destination><[^<>\s]*>|[^\s()<>\[\]]+(?:\([^\s()<>\[\]]*\)[^\s()<>\[\]]*)*)(?:[ \t]+"(?<title>[^"\n]*)")?[ \t]*\)|<(?<angle>[^<>\n]+)>|(?<url>https?:\/\/[^\s<>\[\]`*]+)|(?<emphasis>\*+|_+|~+)|\n/gi;
const markdownEmphasis = {'*': 'em', '_': 'em', '**': 'strong', '__': 'strong', '***': 'strong', '___': 'strong', '~~': 'del'};
const markdownMaxDepth = 12;
const markdownMaxLength = 160 * 1024;

function markdownElement(parent, tag, text) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  parent.append(node);
  return node;
}

function markdownLink(parent, destination, title) {
  if (!/^https?:\/\//i.test(destination) || /[\s\\\u0000-\u001f\u007f]/.test(destination)) return null;
  let url;
  try { url = new URL(destination); } catch { return null; }
  if (!['http:', 'https:'].includes(url.protocol) || !url.hostname) return null;
  const link = markdownElement(parent, 'a');
  link.href = url.href;
  link.target = '_blank';
  link.rel = 'noopener noreferrer';
  if (title !== undefined) link.title = title;
  return link;
}

function markdownInlineTokens(text) {
  const nearest = new Map();
  const codeEnds = new Map();
  // Closing backticks belong to code even when preceded by a literal backslash.
  for (const tick of [...text.matchAll(/`+/g)].reverse()) {
    const length = tick[0].length;
    if (nearest.has(length)) codeEnds.set(tick.index, nearest.get(length));
    nearest.set(length, tick.index);
  }
  const pattern = new RegExp(markdownInline);
  const tokens = [];
  for (let token; (token = pattern.exec(text));) {
    const {ticks, url} = token.groups;
    const codeEnd = ticks && codeEnds.get(token.index);
    if (ticks && codeEnd !== undefined) {
      token.groups.code = text.slice(pattern.lastIndex, codeEnd);
      pattern.lastIndex = codeEnd + ticks.length;
      token[0] = text.slice(token.index, pattern.lastIndex);
    } else if (url) {
      // The surrounding emphasis marker is punctuation, even if URL accepts it.
      const prefix = text.slice(Math.max(0, token.index - 4), token.index);
      const wrapper = prefix.match(/(?:^|[^\p{L}\p{N}_~])(_{1,3}|~~)$/u)?.[1];
      const bare = url.replace(/[.,!?;:]+$/, '');
      if (wrapper && bare.endsWith(wrapper)) {
        token.groups.url = token[0] = bare.slice(0, -wrapper.length);
        pattern.lastIndex = token.index + token[0].length;
      }
    }
    tokens.push(token);
  }
  return tokens;
}

function markdownInlineText(parent, text, links = true) {
  const tokens = markdownInlineTokens(text);
  const closers = new Map();
  const pairs = [];
  // Index closing delimiters once so unpaired formatting stays cheap to render.
  for (let i = tokens.length - 1; i >= 0; i--) {
    const token = tokens[i];
    const marker = token.groups.emphasis;
    if (!Object.hasOwn(markdownEmphasis, marker)) continue;
    const before = text[token.index - 1] || ' ';
    const after = text[token.index + marker.length] || ' ';
    const withinWord = marker[0] === '_' && /[\p{L}\p{N}]/u.test(before) && /[\p{L}\p{N}]/u.test(after);
    if (!withinWord && !/\s/.test(after)) pairs[i] = closers.get(marker);
    if (!withinWord && !/\s/.test(before)) closers.set(marker, i);
  }

  function render(node, start, end, offset, limit, depth) {
    for (let i = start; i < end; i++) {
      const token = tokens[i];
      const {escaped, code, image, label, destination, title, angle, url, emphasis} = token.groups;
      if (token.index > offset) node.append(text.slice(offset, token.index));
      offset = token.index + token[0].length;
      const close = pairs[i];
      if (code !== undefined) {
        let literal = code.replaceAll('\n', ' ');
        if (literal.startsWith(' ') && literal.endsWith(' ') && literal.trim()) literal = literal.slice(1, -1);
        markdownElement(node, 'code', literal);
      } else if (close !== undefined && close < end && depth < markdownMaxDepth && tokens[close].index > offset) {
        const closing = tokens[close];
        let span = markdownElement(node, markdownEmphasis[emphasis]);
        if (emphasis.length === 3) span = markdownElement(span, 'em');
        render(span, i + 1, close, offset, closing.index, depth + 1);
        i = close;
        offset = closing.index + closing[0].length;
      } else if (escaped !== undefined) {
        node.append(escaped);
      } else if (token[0] === '\n') {
        markdownElement(node, 'br');
      } else if (links && label !== undefined && !image) {
        const href = destination.startsWith('<') ? destination.slice(1, -1) : destination;
        const link = markdownLink(node, href, title);
        if (link) markdownInlineText(link, label, false);
        else node.append(token[0]);
      } else if (links && angle !== undefined) {
        const link = markdownLink(node, angle);
        if (link) link.textContent = angle;
        else node.append(token[0]);
      } else if (links && url && (token.index === 0 || /[\s(_~*]/.test(text[token.index - 1]))) {
        let href = url.replace(/[.,!?;:]+$/, '');
        const balance = [...href].reduce((n, ch) => ch === '(' ? n + 1 : ch === ')' ? n - 1 : n, 0);
        if (balance < 0 && href.endsWith(')')) href = href.slice(0, -Math.min(-balance, href.match(/\)+$/)[0].length));
        const link = markdownLink(node, href);
        if (link) {
          link.textContent = href;
          if (href.length < url.length) node.append(url.slice(href.length));
        } else node.append(token[0]);
      } else {
        node.append(token[0]);
      }
    }
    if (offset < limit) node.append(text.slice(offset, limit));
  }

  render(parent, 0, tokens.length, 0, text.length, 0);
}

function markdownTableCells(line) {
  const cells = [''];
  let delimiter = false;
  for (const token of line.trim().matchAll(/\\\||\||[^|\\]+|\\/g)) {
    if (token[0] === '|') {
      cells.push('');
      delimiter = true;
    } else cells[cells.length - 1] += token[0];
  }
  if (!delimiter) return [];
  if (!cells[0]) cells.shift();
  if (!cells.at(-1)) cells.pop();
  return cells.map(cell => cell.trim());
}

function markdownTableHeader(lines, i) {
  if (!lines[i]?.includes('|') || !lines[i + 1] || !/^[ :|\t-]+$/.test(lines[i + 1])) return [];
  const headers = markdownTableCells(lines[i]);
  const dividers = headers.length === 1 && !lines[i + 1].includes('|') ? [lines[i + 1].trim()] : markdownTableCells(lines[i + 1]);
  return headers.length === dividers.length && dividers.every(cell => /^:?-+:?$/.test(cell)) ? headers : [];
}

function markdownTable(parent, lines, i, headers) {
  const table = markdownElement(parent, 'table');
  const head = markdownElement(markdownElement(table, 'thead'), 'tr');
  for (const cell of headers) markdownInlineText(markdownElement(head, 'th'), cell);
  const body = markdownElement(table, 'tbody');
  i += 2;
  while (i < lines.length && lines[i].includes('|') && !markdownFence.test(lines[i]) &&
         !markdownHeading.test(lines[i]) && !markdownListItem.test(lines[i]) && !markdownQuote.test(lines[i])) {
    const cells = markdownTableCells(lines[i]);
    if (!cells.length) break;
    const row = markdownElement(body, 'tr');
    for (const cell of cells.slice(0, headers.length)) markdownInlineText(markdownElement(row, 'td'), cell);
    if (cells.length < headers.length) markdownElement(row, 'td').colSpan = headers.length - cells.length;
    i++;
  }
  return i;
}

function markdownList(parent, lines, i, first, depth) {
  const marker = first[2].at(-1);
  const ordered = /[.)]/.test(marker);
  const list = markdownElement(parent, ordered ? 'ol' : 'ul');
  if (ordered && Number(first[2].slice(0, -1)) !== 1) list.start = Number(first[2].slice(0, -1));
  const baseIndent = first[1].length;
  while (i < lines.length) {
    const item = lines[i].match(markdownListItem);
    if (!item || item[1].length !== baseIndent || item[2].at(-1) !== marker || markdownRule.test(lines[i])) break;
    const indent = baseIndent + item[2].length + Math.min(4, item[3]?.length || 1);
    const body = [item[4] || ''];
    i++;
    while (i < lines.length) {
      const line = lines[i];
      if (!line.trim()) body.push('');
      else if (line.startsWith(' '.repeat(indent))) body.push(line.slice(indent));
      else if (line.startsWith('\t')) body.push(line.slice(1));
      else break;
      i++;
    }
    while (body.length > 1 && !body.at(-1).trim()) body.pop();
    const li = markdownElement(list, 'li');
    markdownBlocks(li, body, depth + 1);
    const paragraph = li.firstChild;
    if (paragraph?.tagName === 'P' && !body.includes('')) {
      const content = document.createDocumentFragment();
      while (paragraph.firstChild) content.append(paragraph.firstChild);
      paragraph.replaceWith(content);
    }
  }
  return i;
}

function markdownBlocks(parent, lines, depth = 0) {
  if (depth >= markdownMaxDepth) {
    markdownElement(parent, 'p', lines.join('\n'));
    return;
  }
  for (let i = 0; i < lines.length;) {
    const line = lines[i];
    if (!line.trim()) { i++; continue; }
    const fence = line.match(markdownFence);
    const heading = line.match(markdownHeading);
    const list = line.match(markdownListItem);
    const headers = markdownTableHeader(lines, i);
    if (fence && (fence[1][0] === '~' || !fence[2].includes('`'))) {
      const code = [];
      const indent = line.indexOf(fence[1]);
      while (++i < lines.length) {
        const content = lines[i];
        const close = content.match(markdownFence);
        if (close && close[1][0] === fence[1][0] && close[1].length >= fence[1].length && !close[2].trim()) break;
        code.push(content.slice(Math.min(indent, content.match(/^ */)[0].length)));
      }
      markdownElement(markdownElement(parent, 'pre'), 'code', code.join('\n'));
      i++;
    } else if (markdownIndent.test(line)) {
      const code = [];
      while (i < lines.length && (!lines[i].trim() || markdownIndent.test(lines[i]))) {
        code.push(lines[i++].replace(markdownIndent, ''));
      }
      while (code.length && !code.at(-1).trim()) code.pop();
      markdownElement(markdownElement(parent, 'pre'), 'code', code.join('\n'));
    } else if (heading) {
      markdownInlineText(markdownElement(parent, 'h' + heading[1].length), (heading[2] || '').replace(/(?:^|\s+)#+[ \t]*$/, '').trim());
      i++;
    } else if (markdownQuote.test(line)) {
      const quoted = [];
      for (let match; i < lines.length && (match = lines[i].match(markdownQuote)); i++) quoted.push(match[1]);
      markdownBlocks(markdownElement(parent, 'blockquote'), quoted, depth + 1);
    } else if (markdownRule.test(line)) {
      markdownElement(parent, 'hr');
      i++;
    } else if (list) {
      i = markdownList(parent, lines, i, list, depth);
    } else if (headers.length) {
      i = markdownTable(parent, lines, i, headers);
    } else {
      const paragraph = [line.trim()];
      i++;
      while (i < lines.length && lines[i].trim()) {
        const next = lines[i];
        const underline = next.match(markdownUnderline);
        if (underline) {
          markdownInlineText(markdownElement(parent, underline[1][0] === '=' ? 'h1' : 'h2'), paragraph.join('\n'));
          paragraph.length = 0;
          i++;
          break;
        }
        if (markdownFence.test(next) || markdownHeading.test(next) || markdownQuote.test(next) ||
            markdownListItem.test(next) || markdownRule.test(next) || markdownTableHeader(lines, i).length) break;
        paragraph.push(next.trim());
        i++;
      }
      if (paragraph.length) markdownInlineText(markdownElement(parent, 'p'), paragraph.join('\n'));
    }
  }
}

function markdown(text) {
  const node = document.createElement('div');
  node.className = 'markdown';
  if (text.length > markdownMaxLength) {
    node.classList.add('markdown-plain');
    node.textContent = text;
  } else {
    markdownBlocks(node, text.replace(/\r\n?/g, '\n').split('\n'));
  }
  return node;
}
