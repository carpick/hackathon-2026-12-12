export function jsonPanelDisplayText(args: {
  dirty: boolean
  draftText: string
  canonical: string
  revisionWhenDirty: number
  visualRevision: number
}): { text: string; staleVisualEdits: boolean } {
  const stale =
    args.dirty && args.revisionWhenDirty !== args.visualRevision
  if (!args.dirty || stale) {
    return { text: args.canonical, staleVisualEdits: stale }
  }
  return { text: args.draftText, staleVisualEdits: false }
}