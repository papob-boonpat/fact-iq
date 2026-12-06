export function LoadingState({ message }: { message: string }) {
  return <output className="block py-12 text-center text-sm text-muted">{message}</output>;
}

export function ErrorState({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div role="alert" className="flex flex-col items-center gap-3 py-12 text-center">
      <div className="text-sm text-bad-ink">{message}</div>
      <button
        type="button"
        onClick={onRetry}
        className="rounded-[10px] border border-line-input bg-surface px-3.5 py-2 text-[13px] font-medium text-ink transition hover:border-brand"
      >
        ลองใหม่
      </button>
    </div>
  );
}
