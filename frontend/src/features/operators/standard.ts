/** Thresholds (percent of standard) used to colour operator performance. */
export type StandardBand = 'met' | 'close' | 'low';

export function standardBand(stdPct: number): StandardBand {
  if (stdPct >= 100) return 'met';
  return stdPct < 80 ? 'low' : 'close';
}
