import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { proxyEvents } from "@/shared/events-proxy";

beforeEach(() => {
  vi.stubEnv("ORCHESTRATOR_URL", "http://orquestador:8080/");
});

afterEach(() => {
  vi.unstubAllEnvs();
});

function streamOf(text: string): ReadableStream<Uint8Array> {
  return new ReadableStream({
    start(controller) {
      controller.enqueue(new TextEncoder().encode(text));
      controller.close();
    },
  });
}

describe("proxyEvents", () => {
  it("reenvía el flujo con el token en la cabecera y sin tocar el contenido", async () => {
    const body = 'retry: 3000\n\nevent: order.changed\ndata: {"orderId":"x"}\n\n';
    const fetchImpl = vi.fn(async () => new Response(streamOf(body), { status: 200 })) as unknown as typeof fetch;
    const controller = new AbortController();

    const res = await proxyEvents("tok", controller.signal, fetchImpl);

    expect(res.status).toBe(200);
    expect(res.headers.get("Content-Type")).toBe("text/event-stream");
    expect(res.headers.get("Cache-Control")).toContain("no-cache");
    expect(await res.text()).toBe(body);
    const [url, init] = vi.mocked(fetchImpl).mock.calls[0] as unknown as [string, RequestInit];
    const headers = init.headers as Record<string, string>;
    expect(url).toBe("http://orquestador:8080/events");
    expect(headers.Authorization).toBe("Bearer tok");
    expect(headers["X-Correlation-Id"]).toBeTruthy();
    expect(init.signal).toBe(controller.signal);
  });

  it("el token nunca va en la URL", async () => {
    const fetchImpl = vi.fn(async () => new Response(streamOf(""), { status: 200 })) as unknown as typeof fetch;
    await proxyEvents("secreto", new AbortController().signal, fetchImpl);
    const [url] = vi.mocked(fetchImpl).mock.calls[0] as unknown as [string];
    expect(url).not.toContain("secreto");
  });

  it("devuelve el 401 del orquestador (sesión vencida) sin cuerpo", async () => {
    const fetchImpl = vi.fn(async () => new Response('{"code":"INVALID_SESSION"}', { status: 401 })) as unknown as typeof fetch;
    const res = await proxyEvents("tok", new AbortController().signal, fetchImpl);
    expect(res.status).toBe(401);
    expect(await res.text()).toBe("");
  });

  it("conserva el Retry-After cuando el cupo está lleno (503)", async () => {
    const fetchImpl = vi.fn(async () => new Response(null, { status: 503, headers: { "Retry-After": "5" } })) as unknown as typeof fetch;
    const res = await proxyEvents("tok", new AbortController().signal, fetchImpl);
    expect(res.status).toBe(503);
    expect(res.headers.get("Retry-After")).toBe("5");
  });

  it("responde 502 si no puede contactar al orquestador", async () => {
    const fetchImpl = vi.fn(async () => {
      throw new TypeError("fetch failed");
    }) as unknown as typeof fetch;
    const res = await proxyEvents("tok", new AbortController().signal, fetchImpl);
    expect(res.status).toBe(502);
  });

  it("falla con claridad si falta ORCHESTRATOR_URL en vez de parecer una caída de red", async () => {
    vi.stubEnv("ORCHESTRATOR_URL", "");
    const fetchImpl = vi.fn() as unknown as typeof fetch;
    await expect(proxyEvents("tok", new AbortController().signal, fetchImpl)).rejects.toThrow("ORCHESTRATOR_URL");
    expect(fetchImpl).not.toHaveBeenCalled();
  });
});
