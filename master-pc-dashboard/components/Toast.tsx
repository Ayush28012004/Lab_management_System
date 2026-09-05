export default function Toast({ message }: { message: string | null }) {
  return (
    <div
      className={`fixed bottom-5 right-5 z-50 bg-ink text-white px-4 py-[11px] text-[12.5px] font-mono pointer-events-none transition-all duration-200 ease-out ${
        message ? "opacity-100 translate-y-0" : "opacity-0 translate-y-1.5"
      }`}
    >
      {message}
    </div>
  );
}
