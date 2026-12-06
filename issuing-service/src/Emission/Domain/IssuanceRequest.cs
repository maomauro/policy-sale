namespace Emission.Domain;

/// <summary>
/// Solicitud de emisión ya normalizada. <c>ExternalRef</c> es el <c>orderId</c> y sirve de clave
/// de idempotencia frente al emisor legado.
/// </summary>
public sealed record IssuanceRequest(
    string ExternalRef,
    SensitiveText Plate,
    SensitiveText Document,
    int VehicleYear,
    string VehicleType,
    string CityCode,
    string Premium,
    string Currency,
    string CorrelationId);
