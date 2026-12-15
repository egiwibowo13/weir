interface CodeBlockProps {
  code: string
  /** Names the block for screen readers. */
  label: string
}

export function CodeBlock({ code, label }: CodeBlockProps) {
  return (
    // Focusable, so that keyboard users can scroll long lines.
    <pre
      role="region"
      aria-label={label}
      tabIndex={0}
      className="m-0 overflow-x-auto rounded-[10px] bg-ink p-4 font-mono text-[13px] leading-[1.6] whitespace-pre text-code-text"
    >
      <code>{code}</code>
    </pre>
  )
}
