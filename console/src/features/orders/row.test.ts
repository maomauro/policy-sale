import { describe, expect, it } from "vitest";
import { STATUS_LABELS, formatCount, formatDateTime, formatMoney, toRow } from "@/features/orders/row";
import { ORDER_STATUSES } from "@/shared/contract";

describe("presentación de órdenes", () => {
  it("todos los estados del contrato tienen su texto", () => {
    for (const status of ORDER_STATUSES) {
      expect(STATUS_LABELS[status]).toBeTruthy();
    }
  });

  it("muestra la hora de Colombia, no la UTC", () => {
    expect(formatDateTime("2026-12-06T18:30:00Z")).toContain("13:30");
  });

  it("una fecha inválida se muestra como raya", () => {
    expect(formatDateTime("no es fecha")).toBe("—");
  });

  it("formatea el valor en pesos con separador de miles", () => {
    const label = formatMoney("1250000.00", "COP");
    expect(label).toMatch(/1\.250\.000/);
  });

  it("sin cotización no hay valor", () => {
    expect(formatMoney(null, null)).toBe("—");
    expect(formatMoney("10", null)).toBe("—");
  });

  it("una moneda desconocida no rompe la lista", () => {
    expect(formatMoney("10.00", "no-es-moneda")).toBe("10.00 no-es-moneda");
  });

  it("formatea la cantidad de registros con separador de miles", () => {
    expect(formatCount(0)).toBe("0");
    expect(formatCount(1234)).toBe("1.234");
  });

  it("toRow deja todo el texto listo y acorta el id", () => {
    const row = toRow({
      id: "0d0c4f0e-0000-4000-8000-000000000001",
      status: "REFUND_REQUIRED",
      amount: "1250000.00",
      currency: "COP",
      createdAt: "2026-12-06T18:30:00Z",
      updatedAt: "2026-12-06T18:35:00Z",
      plateMasked: "***123",
      vehicleType: "MOTORCYCLE",
      vehicleYear: 2020,
      cityCode: "11001",
      timeline: ["CREATED", "QUOTED", "PAYMENT_PENDING", "PAID", "ISSUING", "REFUND_REQUIRED"],
    });
    expect(row).toMatchObject({ shortId: "0d0c4f0e", status: "REFUND_REQUIRED", statusLabel: "Requiere reverso" });
    expect(row).toMatchObject({ plateMasked: "***123", vehicleLabel: "Moto · 2020", cityCode: "11001" });
    expect(row.timeline.map((step) => step.label)).toEqual([
      "Creada",
      "Cotizada",
      "Pago pendiente",
      "Pagada",
      "Emitiendo",
      "Requiere reverso",
    ]);
    expect(row.createdLabel).toContain("13:30");
    expect(row.updatedLabel).toContain("13:35");
  });
});
