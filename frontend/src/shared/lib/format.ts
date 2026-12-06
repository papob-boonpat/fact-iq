export function formatPct(value: number | null, digits = 1): string {
  return value === null ? '-' : `${value.toFixed(digits)}%`;
}

export function formatNumber(value: number): string {
  return value.toLocaleString();
}
