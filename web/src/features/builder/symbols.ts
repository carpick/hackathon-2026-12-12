export function hasEvalSymbol(symbols: readonly string[]): boolean {
  return symbols.some((s) => s.trim().toUpperCase().startsWith('EVAL:'))
}