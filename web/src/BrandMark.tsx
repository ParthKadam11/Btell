export function BrandMark({ className }: { className?: string }) {
  return (
    <svg className={className} viewBox="0 0 32 32" width="28" height="28" aria-hidden="true" focusable="false">
      <rect width="32" height="32" rx="7" fill="#153d42"/>
      <g fill="#f0ecdf">
        <rect x="7" y="6" width="3.6" height="20" rx="0.8"/>
        <rect x="12.4" y="6" width="12.8" height="3.6" rx="0.8"/>
        <rect x="12.4" y="14.2" width="8.6" height="3.6" rx="0.8"/>
        <rect x="12.4" y="22.4" width="12.8" height="3.6" rx="0.8"/>
      </g>
      <rect x="22.2" y="14.2" width="3.6" height="3.6" rx="0.8" fill="#a9d0c5"/>
    </svg>
  );
}
