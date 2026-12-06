import Link from "next/link";

export default function NotFound() {
  return (
    <main className="center">
      <div className="card">
        <h1>No encontrado</h1>
        <p className="muted">La página o la orden que buscas no existe.</p>
        <p>
          <Link href="/orders">Ir a las órdenes</Link>
        </p>
      </div>
    </main>
  );
}
