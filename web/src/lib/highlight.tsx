import type { ReactNode } from 'react'

export type CodeLanguage =
  | 'javascript'
  | 'typescript'
  | 'json'
  | 'html'
  | 'css'
  | 'go'
  | 'java'
  | 'python'
  | 'php'
  | 'shell'
  | 'yaml'
  | 'markdown'
  | 'text'

const EXTENSIONS: Record<string, CodeLanguage> = {
  js: 'javascript',
  mjs: 'javascript',
  cjs: 'javascript',
  jsx: 'javascript',
  ts: 'typescript',
  tsx: 'typescript',
  json: 'json',
  jsonc: 'json',
  html: 'html',
  htm: 'html',
  xml: 'html',
  css: 'css',
  scss: 'css',
  go: 'go',
  java: 'java',
  py: 'python',
  php: 'php',
  sh: 'shell',
  bash: 'shell',
  zsh: 'shell',
  yml: 'yaml',
  yaml: 'yaml',
  md: 'markdown',
  markdown: 'markdown',
}

export function languageForPath(path: string): CodeLanguage {
  const name = path.split('/').pop()?.toLowerCase() ?? ''
  if (name === 'dockerfile') return 'shell'
  if (name.startsWith('.env')) return 'shell'
  const ext = name.includes('.') ? name.split('.').pop() ?? '' : ''
  return EXTENSIONS[ext] ?? 'text'
}

export function languageLabel(language: CodeLanguage): string {
  const labels: Record<CodeLanguage, string> = {
    javascript: 'JavaScript',
    typescript: 'TypeScript',
    json: 'JSON',
    html: 'HTML',
    css: 'CSS',
    go: 'Go',
    java: 'Java',
    python: 'Python',
    php: 'PHP',
    shell: 'Shell',
    yaml: 'YAML',
    markdown: 'Markdown',
    text: 'Text',
  }
  return labels[language]
}

const KEYWORDS: Partial<Record<CodeLanguage, Set<string>>> = {
  javascript: new Set(
    'async await break case catch class const continue default delete do else export extends finally for from function if import in instanceof let new of return static super switch this throw try typeof var void while yield true false null undefined'.split(' '),
  ),
  typescript: new Set(
    'async await break case catch class const continue default delete do else enum export extends finally for from function if implements import in instanceof interface let namespace new of private protected public readonly return static super switch this throw try type typeof var void while yield true false null undefined string number boolean any unknown never'.split(' '),
  ),
  go: new Set(
    'break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var true false nil iota'.split(' '),
  ),
  java: new Set(
    'abstract boolean break byte case catch char class const continue default do double else enum extends final finally float for goto if implements import instanceof int interface long native new package private protected public return short static strictfp super switch synchronized this throw throws transient try void volatile while true false null var record sealed permits'.split(' '),
  ),
  python: new Set(
    'and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield True False None'.split(' '),
  ),
  php: new Set(
    'abstract and array as break callable case catch class clone const continue declare default do echo else elseif empty enddeclare endfor endforeach endif endswitch endwhile extends final finally fn for foreach function global goto if implements include include_once instanceof insteadof interface isset list match namespace new or print private protected public require require_once return static switch throw trait try unset use var while xor yield true false null'.split(' '),
  ),
  shell: new Set(
    'if then else elif fi for while until do done case esac function in select time coproc echo printf read local export return exit set unset shift source'.split(' '),
  ),
  css: new Set('important media supports keyframes font-face import charset namespace'.split(' ')),
  yaml: new Set('true false null yes no on off'.split(' ')),
  json: new Set('true false null'.split(' ')),
}

const TYPES: Partial<Record<CodeLanguage, Set<string>>> = {
  go: new Set(
    'string int int8 int16 int32 int64 uint uint8 uint16 uint32 uint64 float32 float64 bool byte rune error any comparable'.split(' '),
  ),
  java: new Set('String Integer Long Double Boolean Object List Map Set Optional'.split(' ')),
  python: new Set('str int float bool list dict set tuple bytes object print len range type isinstance'.split(' ')),
  javascript: new Set('console Math JSON Object Array String Number Boolean Promise Error Map Set Date'.split(' ')),
  typescript: new Set('console Math JSON Object Array String Number Boolean Promise Error Map Set Date Record Partial'.split(' ')),
}

const COLORS = {
  comment: 'text-[#6a737d] italic',
  string: 'text-[#a5d6a7]',
  keyword: 'text-[#ff7b93]',
  number: 'text-[#f8c555]',
  type: 'text-[#4ec9b0]',
  func: 'text-[#82aaff]',
  property: 'text-[#9cdcfe]',
  tag: 'text-[#ff7b93]',
  attr: 'text-[#ffcb6b]',
  plain: 'text-[#d6deeb]',
  punctuation: 'text-[#89ddff]',
}

interface Token {
  text: string
  className: string
}

function tokenize(code: string, language: CodeLanguage): Token[] {
  const tokens: Token[] = []
  const keywords = KEYWORDS[language] ?? new Set<string>()
  const types = TYPES[language] ?? new Set<string>()
  let i = 0
  const push = (text: string, className: string) => {
    if (text) tokens.push({ text, className })
  }
  while (i < code.length) {
    const rest = code.slice(i)
    let match: RegExpMatchArray | null = null
    if (language === 'markdown') {
      if ((match = rest.match(/^#{1,6}[^\n]*/m)) && (i === 0 || code[i - 1] === '\n')) {
        push(match[0], 'text-[#82aaff] font-semibold')
        i += match[0].length
        continue
      }
      if ((match = rest.match(/^```[^\n]*\n[\s\S]*?(?:```|$)/))) {
        push(match[0], COLORS.string)
        i += match[0].length
        continue
      }
      if ((match = rest.match(/`[^`\n]+`/))) {
        push(match[0], COLORS.string)
        i += match[0].length
        continue
      }
      if ((match = rest.match(/\[[^\]\n]*\]\([^)\n]*\)/))) {
        push(match[0], COLORS.func)
        i += match[0].length
        continue
      }
      if ((match = rest.match(/(\*\*|__)[^\n]+?\1/))) {
        push(match[0], 'text-[#ffcb6b] font-semibold')
        i += match[0].length
        continue
      }
    }
    if (language === 'html' && (match = rest.match(/^<!--[\s\S]*?(?:-->|$)/))) {
      push(match[0], COLORS.comment)
      i += match[0].length
      continue
    }
    if (
      ['javascript', 'typescript', 'go', 'java', 'php', 'css'].includes(language) &&
      (match = rest.match(/^\/\*[\s\S]*?(?:\*\/|$)/))
    ) {
      push(match[0], COLORS.comment)
      i += match[0].length
      continue
    }
    if (
      ['javascript', 'typescript', 'go', 'java', 'php'].includes(language) &&
      (match = rest.match(/^\/\/[^\n]*/))
    ) {
      push(match[0], COLORS.comment)
      i += match[0].length
      continue
    }
    if (
      ['python', 'shell', 'yaml'].includes(language) &&
      (match = rest.match(/^#[^\n]*/))
    ) {
      push(match[0], COLORS.comment)
      i += match[0].length
      continue
    }
    if (language === 'html' && (match = rest.match(/^<\/?[A-Za-z][\w-]*/))) {
      push(match[0], COLORS.tag)
      i += match[0].length
      continue
    }
    if (language === 'html' && (match = rest.match(/^[A-Za-z-]+(?=\s*=)/))) {
      push(match[0], COLORS.attr)
      i += match[0].length
      continue
    }
    if (
      language === 'css' &&
      (match = rest.match(/^[.#]?[A-Za-z-][\w-]*(?=\s*\{)/))
    ) {
      push(match[0], COLORS.func)
      i += match[0].length
      continue
    }
    if (
      (language === 'css' || language === 'yaml' || language === 'json') &&
      (match = rest.match(/^"?(?:[A-Za-z_$][\w$-]*|-{1,2}[\w-]+)"?(?=\s*:)/))
    ) {
      push(match[0], COLORS.property)
      i += match[0].length
      continue
    }
    if (
      language === 'shell' &&
      (match = rest.match(/^\$\{?[A-Za-z_][A-Za-z0-9_]*\}?/))
    ) {
      push(match[0], COLORS.property)
      i += match[0].length
      continue
    }
    if (language === 'php' && (match = rest.match(/^\$[A-Za-z_][A-Za-z0-9_]*/))) {
      push(match[0], COLORS.property)
      i += match[0].length
      continue
    }
    if ((match = rest.match(/^"(?:\\.|[^"\\\n])*"|^'(?:\\.|[^'\\\n])*'|^`(?:\\.|[^`\\])*`/))) {
      push(match[0], COLORS.string)
      i += match[0].length
      continue
    }
    if ((match = rest.match(/^@[\w-]+/))) {
      push(match[0], COLORS.keyword)
      i += match[0].length
      continue
    }
    if ((match = rest.match(/^0[xX][0-9a-fA-F_]+|^\d[\d_]*(?:\.\d+)?(?:[eE][+-]?\d+)?[fFdDlL]?/))) {
      push(match[0], COLORS.number)
      i += match[0].length
      continue
    }
    if ((match = rest.match(/^[A-Za-z_$][A-Za-z0-9_$]*/))) {
      const word = match[0]
      const after = rest.slice(word.length)
      if (keywords.has(word)) push(word, COLORS.keyword)
      else if (types.has(word) || /^[A-Z]/.test(word)) push(word, COLORS.type)
      else if (/^\s*\(/.test(after)) push(word, COLORS.func)
      else if (/^\s*:/.test(after) && language !== 'css') push(word, COLORS.property)
      else push(word, COLORS.plain)
      i += word.length
      continue
    }
    push(code[i], /[{}()[\];,.=<>+\-*/%!&|?:]/.test(code[i]) ? COLORS.punctuation : COLORS.plain)
    i += 1
  }
  return tokens
}

export function highlightCode(code: string, language: CodeLanguage): ReactNode {
  return tokenize(code, language).map((token, index) => (
    <span key={index} className={token.className}>
      {token.text}
    </span>
  ))
}
