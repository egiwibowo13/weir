// Fails when UI copy contains a hyphen or a dash (plan 3.2).
//
// Checked: JSX text, strings rendered in JSX, the text props and properties
// below, and any other string that reads like a sentence (starts with a capital
// letter and has a space). Tests and generated files are skipped.
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import ts from 'typescript'

const dashes = /[-‐-―−]/

const textNames = new Set([
  'alt',
  'aria-label',
  'description',
  'error',
  'help',
  'hint',
  'label',
  'message',
  'placeholder',
  'subtitle',
  'title',
])

// Also props such as confirmLabel, dialogTitle and emptyText.
const isTextName = (name) => textNames.has(name) || /(Label|Title|Text)$/.test(name)

function nameOf(node) {
  return node && (ts.isIdentifier(node) || ts.isStringLiteralLike(node) || ts.isJsxNamespacedName(node))
    ? node.getText().replace(/^['"]|['"]$/g, '')
    : ''
}

/** Whether a string is shown to people, judged by where it is used. */
function isCopy(node) {
  let child = node
  for (let parent = node.parent; parent; child = parent, parent = parent.parent) {
    if (ts.isJsxAttribute(parent)) return isTextName(nameOf(parent.name))
    if (ts.isJsxExpression(parent) && (ts.isJsxElement(parent.parent) || ts.isJsxFragment(parent.parent))) return true
    if (ts.isPropertyAssignment(parent) && parent.initializer === child) return isTextName(nameOf(parent.name))
    // Only these pass a value on. Anything else, such as a call, ends the search.
    const passesOn =
      ts.isConditionalExpression(parent) ||
      ts.isBinaryExpression(parent) ||
      ts.isParenthesizedExpression(parent) ||
      ts.isTemplateExpression(parent) ||
      ts.isTemplateSpan(parent) ||
      ts.isJsxExpression(parent)
    if (!passesOn) return false
    if (ts.isConditionalExpression(parent) && parent.condition === child) return false
  }
  return false
}

// A capitalized word and more after it. A digit right after the first letter,
// as in an SVG path, is not a word.
const looksLikeSentence = (text) => /^\p{Lu}[\p{L}'’-]*[,.:!?]? /u.test(text.trim())

/** Returns the copy with dashes in one source file. */
export function findCopyIssues(fileName, source) {
  const kind = fileName.endsWith('x') ? ts.ScriptKind.TSX : ts.ScriptKind.TS
  const file = ts.createSourceFile(fileName, source, ts.ScriptTarget.Latest, true, kind)
  const issues = []

  const report = (node, text) => {
    const { line } = file.getLineAndCharacterOfPosition(node.getStart())
    issues.push({ line: line + 1, text: text.trim() })
  }

  const visit = (node) => {
    if (ts.isImportDeclaration(node) || ts.isExportDeclaration(node) || ts.isLiteralTypeNode(node)) return
    if (ts.isJsxText(node)) {
      if (dashes.test(node.text)) report(node, node.text)
    } else if (ts.isStringLiteralLike(node) || ts.isTemplateHead(node) || ts.isTemplateMiddle(node) || ts.isTemplateTail(node)) {
      if (dashes.test(node.text) && (isCopy(node) || looksLikeSentence(node.text))) report(node, node.text)
    }
    ts.forEachChild(node, visit)
  }
  visit(file)
  return issues
}

function sourceFiles(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) return entry.name === 'test' ? [] : sourceFiles(path)
    return /\.tsx?$/.test(entry.name) && !/\.(test|d)\.tsx?$/.test(entry.name) ? [path] : []
  })
}

function main() {
  const root = fileURLToPath(new URL('..', import.meta.url))
  let failed = 0
  for (const path of sourceFiles(join(root, 'src'))) {
    for (const issue of findCopyIssues(path, readFileSync(path, 'utf8'))) {
      console.error(`${relative(root, path)}:${issue.line}: no hyphens in UI copy: ${issue.text}`)
      failed++
    }
  }
  const title = /<title>([^<]*)<\/title>/.exec(readFileSync(join(root, 'index.html'), 'utf8'))?.[1] ?? ''
  if (dashes.test(title)) {
    console.error(`index.html: no hyphens in UI copy: ${title}`)
    failed++
  }
  if (failed > 0) process.exit(1)
  console.log('lint:copy ok')
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) main()
