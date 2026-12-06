/** Indica si la pantalla se actualiza sola. Lo que dice no depende solo del color. */
export function LiveStatus({ connected }: { connected: boolean }) {
  return (
    <span className="live" data-connected={connected} role="status">
      <span className="live-dot" aria-hidden="true" />
      {connected ? "En vivo" : "Reconectando…"}
    </span>
  );
}
