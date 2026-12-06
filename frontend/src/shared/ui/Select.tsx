import type { SelectHTMLAttributes } from 'react';
import { cn } from '@/shared/lib/cn';

interface SelectProps<V extends string>
  extends Omit<SelectHTMLAttributes<HTMLSelectElement>, 'onChange' | 'value'> {
  options: readonly { value: V; label: string }[];
  value: V;
  onValueChange: (value: V) => void;
}

export const CONTROL_CLASS =
  'h-10 rounded-[10px] border border-line-input bg-canvas px-3 text-sm text-ink outline-none focus-visible:border-brand focus-visible:ring-2 focus-visible:ring-brand/20';

export function Select<V extends string>({
  options,
  value,
  onValueChange,
  className,
  ...props
}: SelectProps<V>) {
  return (
    <select
      {...props}
      value={value}
      onChange={(event) => onValueChange(event.target.value as V)}
      className={cn(CONTROL_CLASS, className)}
    >
      {options.map((option) => (
        <option key={option.value} value={option.value}>
          {option.label}
        </option>
      ))}
    </select>
  );
}
