"use client";

import { useActionState } from "react";
import { loginAction } from "@/features/operations/actions";
import type { LoginState } from "@/features/operations/types";

const INITIAL: LoginState = {};

export function LoginForm({ expired }: { expired: boolean }) {
  const [state, formAction, pending] = useActionState(loginAction, INITIAL);

  return (
    <form action={formAction} className="card login">
      <h1>Consola de operaciones</h1>
      <p className="muted">Inicia sesión para ver y operar las órdenes.</p>
      {expired && !state.error ? (
        <p role="status" className="notice">
          Tu sesión venció. Inicia sesión de nuevo.
        </p>
      ) : null}
      {state.error ? (
        <p role="alert" className="error">
          {state.error}
        </p>
      ) : null}
      <label htmlFor="username">Usuario</label>
      <input id="username" name="username" type="text" autoComplete="username" required maxLength={100} />
      <label htmlFor="password">Contraseña</label>
      <input id="password" name="password" type="password" autoComplete="current-password" required maxLength={1024} />
      <button type="submit" disabled={pending}>
        {pending ? "Entrando…" : "Entrar"}
      </button>
    </form>
  );
}
