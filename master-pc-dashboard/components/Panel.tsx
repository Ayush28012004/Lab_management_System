export default function Panel({
  title,
  children,
  className = "",
}: {
  title?: string;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={`panel ${className}`}>
      <span className="panel-corner-tl" />
      <span className="panel-corner-tr" />
      <span className="panel-corner-br" />
      <span className="panel-corner-bl" />
      {title && (
        <h3 className="m-0 mb-3.5 text-xs uppercase tracking-[0.08em] text-ink-soft font-semibold">
          {title}
        </h3>
      )}
      {children}
    </div>
  );
}
