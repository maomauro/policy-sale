"use server";

import { redirect } from "next/navigation";
import { describeError } from "@/shared/errors";
import { clearSession, saveSession } from "@/shared/session";
import { login } from "@/features/operations/api";
import type { LoginState } from "@/features/operations/types";

function field(form: FormData, name: string): string {
  const value = form.get(name);
  return typeof value === "string" ? value : "";
}

/** Inicia sesión con el orquestador y guarda el token en una cookie httpOnly. */
export async function loginAction(_previous: LoginState, form: FormData): Promise<LoginState> {
  const username = field(form, "username").trim();
  const password = field(form, "password");
  if (username === "" || password === "") {
    return { error: "Escribe tu usuario y tu contraseña." };
  }
  try {
    const session = await login(username, password);
    await saveSession(session.token, session.expiresAt);
  } catch (error) {
    return { error: describeError(error) };
  }
  redirect("/orders");
}

/** Cierra la sesión: el token no se puede revocar antes de vencer (ADR-0008), solo se borra la cookie. */
export async function logoutAction(): Promise<void> {
  await clearSession();
  redirect("/login");
}
