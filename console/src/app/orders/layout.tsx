import type { ReactNode } from "react";
import { getSession } from "@/features/operations/api";
import { logoutAction } from "@/features/operations/actions";
import { withSession } from "@/shared/session";

export default async function OrdersLayout({ children }: { children: ReactNode }) {
  const session = await withSession((token) => getSession(token));
  return (
    <>
      <header className="topbar">
        <strong>policy-sale · Operaciones</strong>
        <form action={logoutAction} className="who">
          <span>
            Operador: <strong>{session.operator}</strong>
          </span>
          <button type="submit" className="secondary">
            Salir
          </button>
        </form>
      </header>
      <main className="page">{children}</main>
    </>
  );
}
