import { yaml } from '@codemirror/lang-yaml'
import { EditorState } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import { basicSetup } from 'codemirror'
import { useEffect, useRef } from 'react'

interface YamlEditorProps {
  value: string
  onChange: (value: string) => void
  readOnly?: boolean
  label: string
}

const theme = EditorView.theme({
  '&': { fontSize: '13px', border: '1px solid #D5DAE1', borderRadius: '10px', backgroundColor: '#FFFFFF' },
  '&.cm-focused': { outline: '2px solid #0B6E6E' },
  '.cm-scroller': { fontFamily: "'IBM Plex Mono', monospace", lineHeight: '1.6', minHeight: '260px' },
  '.cm-gutters': { borderRadius: '10px 0 0 10px' },
})

/** CodeMirror 6 in YAML mode. The text lives in the parent. */
export function YamlEditor({ value, onChange, readOnly, label }: YamlEditorProps) {
  const host = useRef<HTMLDivElement>(null)
  const view = useRef<EditorView | null>(null)
  const change = useRef(onChange)

  useEffect(() => {
    change.current = onChange
  })

  useEffect(() => {
    const editor = new EditorView({
      parent: host.current ?? undefined,
      state: EditorState.create({
        doc: value,
        extensions: [
          basicSetup,
          yaml(),
          theme,
          EditorState.readOnly.of(Boolean(readOnly)),
          EditorView.contentAttributes.of({ 'aria-label': label }),
          EditorView.updateListener.of((update) => {
            if (update.docChanged) change.current(update.state.doc.toString())
          }),
        ],
      }),
    })
    view.current = editor
    return () => {
      editor.destroy()
      view.current = null
    }
    // The editor is created once. Later text changes come in through the effect below.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [readOnly, label])

  useEffect(() => {
    const editor = view.current
    if (editor && editor.state.doc.toString() !== value) {
      editor.dispatch({ changes: { from: 0, to: editor.state.doc.length, insert: value } })
    }
  }, [value])

  return <div ref={host} />
}
