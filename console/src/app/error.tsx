"use client";

export default function ErrorPage({ reset }: { error: Error & { digest?: string }; reset: () => void }) {
  return (
    <main className="center">
      <div className="card" role="alert">
        <h1>Algo salió mal</h1>
        <p className="muted">No se pudo cargar la consola. Reintenta; si sigue igual, avisa al equipo.</p>
        <button type="button" onClick={reset}>
          Reintentar
        </button>
      </div>
    </main>
  );
}
