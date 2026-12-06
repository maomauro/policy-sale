// Sesión del operador en la consola: el token del orquestador va en una cookie httpOnly, así el
// JavaScript del navegador no puede leerlo (ADR-0008).
import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { ApiError } from "@/shared/orchestrator";

export const SESSION_COOKIE = "ps_session";

export async function readToken(): Promise<string | undefined> {
  return (await cookies()).get(SESSION_COOKIE)?.value;
}

export async function saveSession(token: string, expiresAt: string): Promise<void> {
  (await cookies()).set(SESSION_COOKIE, token, {
    httpOnly: true,
    sameSite: "lax",
    // Con HTTPS (producción) se activa con COOKIE_SECURE=true; en local se usa http://localhost.
    secure: process.env.COOKIE_SECURE === "true",
    path: "/",
    expires: new Date(expiresAt),
  });
}

export async function clearSession(): Promise<void> {
  (await cookies()).delete(SESSION_COOKIE);
}

/**
 * Ejecuta una llamada con el token de la sesión. Sin cookie, o si el orquestador responde 401
 * (token vencido o inválido), lleva al operador al login.
 */
export async function withSession<T>(run: (token: string) => Promise<T>): Promise<T> {
  const token = await readToken();
  if (!token) {
    redirect("/login");
  }
  try {
    return await run(token);
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      redirect("/login?expired=1");
    }
    throw error;
  }
}
