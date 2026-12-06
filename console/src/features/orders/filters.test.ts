import { describe, expect, it } from "vitest";
import { SearchInput, bogotaDayStart, bogotaNextDayStart, buildListQuery, filtersFromForm } from "@/features/orders/filters";

describe("buildListQuery", () => {
  it("sin filtros solo pide la página", () => {
    expect(buildListQuery({})).toBe("limit=10");
  });

  it("arma estado, placa, documento y cursor sin espacios sobrantes", () => {
    const query = buildListQuery({ status: "PAID", plate: " ABC123 ", document: "" }, "cur", 50);
    expect(query).toBe("status=PAID&plate=ABC123&cursor=cur&limit=50");
  });

  it("convierte los días de Colombia a instantes UTC, con el límite superior exclusivo", () => {
    const params = new URLSearchParams(buildListQuery({ createdFrom: "2026-12-06", createdTo: "2026-12-06" }));
    expect(params.get("createdFrom")).toBe("2026-12-06T05:00:00.000Z");
    expect(params.get("createdTo")).toBe("2026-12-07T05:00:00.000Z");
  });

  it("ignora un día mal escrito en vez de enviarlo", () => {
    const params = new URLSearchParams(buildListQuery({ createdFrom: "06/12/2026" }));
    expect(params.has("createdFrom")).toBe(false);
  });

  it("codifica los caracteres especiales", () => {
    expect(buildListQuery({ plate: "A&B=1" })).toBe("plate=A%26B%3D1&limit=10");
  });
});

describe("días de Colombia", () => {
  it("el día empieza a las 05:00 UTC (UTC-5, sin horario de verano)", () => {
    expect(bogotaDayStart("2026-01-01")).toBe("2026-01-01T05:00:00.000Z");
    expect(bogotaDayStart("2026-07-01")).toBe("2026-07-01T05:00:00.000Z");
  });

  it("el día siguiente cruza el fin de mes y de año", () => {
    expect(bogotaNextDayStart("2026-12-31")).toBe("2027-01-01T05:00:00.000Z");
  });

  it("devuelve undefined si no es AAAA-MM-DD", () => {
    expect(bogotaDayStart("2026-12-6")).toBeUndefined();
    expect(bogotaNextDayStart("hoy")).toBeUndefined();
  });
});

describe("filtersFromForm", () => {
  it("lee los campos y descarta los vacíos", () => {
    const form = new FormData();
    form.set("status", "ISSUED");
    form.set("plate", "  qwe789 ");
    form.set("document", "   ");
    form.set("createdFrom", "2026-12-01");
    expect(filtersFromForm(form)).toEqual({
      status: "ISSUED",
      plate: "qwe789",
      document: undefined,
      createdFrom: "2026-12-01",
      createdTo: undefined,
    });
  });

  it("ignora un estado que no existe", () => {
    const form = new FormData();
    form.set("status", "HACKED");
    expect(filtersFromForm(form).status).toBeUndefined();
  });
});

describe("SearchInput (lo que llega del navegador a la acción de servidor)", () => {
  it("acepta filtros válidos y un cursor", () => {
    expect(SearchInput.safeParse({ filters: { status: "PAID" }, cursor: "abc", limit: 50 }).success).toBe(true);
  });

  it("rechaza estados inventados, textos enormes y cursores enormes", () => {
    expect(SearchInput.safeParse({ filters: { status: "HACKED" } }).success).toBe(false);
    expect(SearchInput.safeParse({ filters: { plate: "x".repeat(41) } }).success).toBe(false);
    expect(SearchInput.safeParse({ filters: {}, cursor: "x".repeat(513) }).success).toBe(false);
    expect(SearchInput.safeParse({ filters: {}, limit: 101 }).success).toBe(false);
    expect(SearchInput.safeParse({ filters: {}, limit: 0 }).success).toBe(false);
    expect(SearchInput.safeParse({ filters: {}, limit: 2.5 }).success).toBe(false);
    expect(SearchInput.safeParse("no es un objeto").success).toBe(false);
  });
});
