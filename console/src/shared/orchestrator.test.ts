import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { z } from "zod";
import { ApiError, callOrchestrator } from "@/shared/orchestrator";
import { describeError } from "@/shared/errors";

const Pong = z.object({ pong: z.string() });

function respond(status: number, body: unknown, headers: Record<string, string> = {}): typeof fetch {
  return vi.fn(async () => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json", ...headers } })) as unknown as typeof fetch;
}

beforeEach(() => {
  vi.stubEnv("ORCHESTRATOR_URL", "http://orquestador:8080/");
});

afterEach(() => {
  vi.unstubAllEnvs();
});

describe("callOrchestrator", () => {
  it("envía el token, un correlation-id válido y usa la URL sin barra final", async () => {
    const fetchImpl = respond(200, { pong: "ok" });
    const result = await callOrchestrator("/ping", { schema: Pong, token: "tok", fetchImpl });

    expect(result).toEqual({ pong: "ok" });
    const [url, init] = vi.mocked(fetchImpl).mock.calls[0] as [string, RequestInit];
    const headers = init.headers as Record<string, string>;
    expect(url).toBe("http://orquestador:8080/ping");
    expect(headers.Authorization).toBe("Bearer tok");
    expect(headers["X-Correlation-Id"]).toMatch(/^[A-Za-z0-9._-]{1,64}$/);
    expect(init.cache).toBe("no-store");
  });

  it("no envía Authorization sin token y manda el cuerpo como JSON", async () => {
    const fetchImpl = respond(200, { pong: "ok" });
    await callOrchestrator("/auth/login", { schema: Pong, method: "POST", body: { username: "ana" }, fetchImpl });

    const [, init] = vi.mocked(fetchImpl).mock.calls[0] as [string, RequestInit];
    const headers = init.headers as Record<string, string>;
    expect(headers.Authorization).toBeUndefined();
    expect(headers["Content-Type"]).toBe("application/json");
    expect(init.method).toBe("POST");
    expect(init.body).toBe('{"username":"ana"}');
  });

  it("traduce un Problem Details a ApiError con su código", async () => {
    const fetchImpl = respond(401, { code: "INVALID_SESSION", detail: "venció", correlationId: "abc" });
    const error = await callOrchestrator("/orders", { schema: Pong, fetchImpl }).catch((e: unknown) => e);

    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ status: 401, code: "INVALID_SESSION", correlationId: "abc" });
  });

  it("lee Retry-After cuando el orquestador limita los intentos", async () => {
    const fetchImpl = respond(429, { code: "TOO_MANY_ATTEMPTS" }, { "Retry-After": "61" });
    const error = (await callOrchestrator("/auth/login", { schema: Pong, fetchImpl }).catch((e: unknown) => e)) as ApiError;

    expect(error.retryAfter).toBe(61);
    expect(describeError(error)).toContain("61 s");
  });

  it("usa un código genérico si el error no trae Problem Details", async () => {
    const fetchImpl = vi.fn(async () => new Response("<html>bad gateway</html>", { status: 502 })) as unknown as typeof fetch;
    const error = (await callOrchestrator("/orders", { schema: Pong, fetchImpl }).catch((e: unknown) => e)) as ApiError;

    expect(error).toMatchObject({ status: 502, code: "HTTP_502" });
  });

  it("trata una respuesta que no cumple el contrato como error, no como dato a medias", async () => {
    const error = (await callOrchestrator("/ping", { schema: Pong, fetchImpl: respond(200, { pong: 7 }) }).catch((e: unknown) => e)) as ApiError;

    expect(error).toMatchObject({ status: 502, code: "INVALID_RESPONSE" });
  });

  it("avisa cuando el orquestador no responde", async () => {
    const fetchImpl = vi.fn(async () => {
      throw new TypeError("fetch failed");
    }) as unknown as typeof fetch;
    const error = (await callOrchestrator("/ping", { schema: Pong, fetchImpl }).catch((e: unknown) => e)) as ApiError;

    expect(error).toMatchObject({ status: 0, code: "UNREACHABLE" });
    expect(describeError(error)).toContain("contactar");
  });

  it("falla con claridad si falta ORCHESTRATOR_URL", async () => {
    vi.stubEnv("ORCHESTRATOR_URL", "");
    await expect(callOrchestrator("/ping", { schema: Pong, fetchImpl: respond(200, { pong: "ok" }) })).rejects.toThrow("ORCHESTRATOR_URL");
  });
});

describe("describeError", () => {
  it("no repite datos de la respuesta y agrega la referencia en errores no previstos", () => {
    const text = describeError(new ApiError(500, "INTERNAL_ERROR", "detalle interno con datos", "corr-9"));
    expect(text).toContain("corr-9");
    expect(text).not.toContain("detalle interno");
  });

  it("da un texto genérico para lo que no es ApiError", () => {
    expect(describeError(new Error("boom"))).toBe("Ocurrió un error inesperado.");
  });
});
