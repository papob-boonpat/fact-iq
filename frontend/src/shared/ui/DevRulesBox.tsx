export function DevRulesBox({ rules }: { rules: string[] }) {
  return (
    <details open className="rounded-[14px] border border-dashed border-line-input bg-inset px-6 py-5">
      <summary className="cursor-pointer text-sm font-semibold text-ink-2">กติกาสำหรับทีมพัฒนา</summary>
      <ul className="mt-3 list-disc space-y-2 pl-5 text-[13px] leading-relaxed text-ink-3">
        {rules.map((rule) => (
          <li key={rule}>{rule}</li>
        ))}
      </ul>
    </details>
  );
}
