namespace Emission.Domain;

/// <summary>Los cuatro resultados tipados que recibe el orquestador (ADR-0002).</summary>
public abstract record IssuanceOutcome;

/// <summary>La póliza existe. Si ya existía para esa <c>ExternalRef</c>, es la misma.</summary>
public sealed record Issued(string ExternalRef, string PolicyNumber) : IssuanceOutcome;

/// <summary>Error final: no se reintenta.</summary>
public sealed record BusinessError(string Code, string Message) : IssuanceOutcome;

/// <summary>Falla técnica reintentable (ADR-0005).</summary>
public sealed record TechnicalError(string Cause) : IssuanceOutcome;

/// <summary>
/// No se sabe si la póliza se emitió. Se reintenta con la misma <c>ExternalRef</c>: el servicio
/// consulta al emisor antes de emitir y no reemite si la póliza ya existe.
/// </summary>
public sealed record UnknownResult(string ExternalRef, string Cause) : IssuanceOutcome;

public static class IssuanceCodes
{
    public const string InvalidRequest = "SolicitudInválida";
    public const string TechnicalError = "ISSUER_TECHNICAL_ERROR";
    public const string ResultUnknown = "ISSUER_RESULT_UNKNOWN";
    public const string BusinessError = "ISSUER_BUSINESS_ERROR";
}
