type CsvValue = string | number | null;

/** UTF-8 byte order mark so that Excel reads Thai text correctly. */
const BOM = '﻿';

function escapeCell(value: CsvValue): string {
  let text = value === null ? '' : String(value);
  // Stop spreadsheet apps from evaluating text as a formula. A lone "-" is a
  // normal "no value" marker and is left as is.
  if (typeof value === 'string' && /^(?:[=+@\t\r]|-.)/.test(text)) {
    text = `'${text}`;
  }
  return /[",\r\n]/.test(text) ? `"${text.replaceAll('"', '""')}"` : text;
}

export function toCsvBlob(header: string[], rows: CsvValue[][]): Blob {
  const lines = [header, ...rows].map((row) => row.map(escapeCell).join(','));
  return new Blob([BOM + lines.join('\n')], { type: 'text/csv;charset=utf-8;' });
}
