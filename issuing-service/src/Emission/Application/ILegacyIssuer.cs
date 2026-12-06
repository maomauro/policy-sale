using Emission.Domain;

namespace Emission.Application;

/// <summary>
/// Puerto hacia el emisor legado. Cada respuesta ya viene traducida a un <see cref="LegacyReply"/>:
/// el caso de uso no conoce HTTP.
/// </summary>
public interface ILegacyIssuer
{
    /// <summary>Consulta si ya existe una póliza para la <c>ExternalRef</c> de la solicitud.</summary>
    Task<LegacyReply> FindAsync(IssuanceRequest request, CancellationToken cancellationToken);

    /// <summary>Pide emitir la póliza.</summary>
    Task<LegacyReply> IssueAsync(IssuanceRequest request, CancellationToken cancellationToken);
}

/// <summary>Lo que dijo el emisor legado, sin detalles de transporte.</summary>
public abstract record LegacyReply
{
    /// <summary>Hay póliza (recién emitida o ya existente).</summary>
    public sealed record Policy(string PolicyNumber) : LegacyReply;

    /// <summary>No hay póliza para esa referencia.</summary>
    public sealed record NotFound : LegacyReply;

    /// <summary>El emisor rechazó la solicitud de forma definitiva.</summary>
    public sealed record Rejected(string Code, string Message) : LegacyReply;

    /// <summary>El emisor declaró una falla técnica.</summary>
    public sealed record TechnicalFailure(string Cause) : LegacyReply;

    /// <summary>No hubo respuesta usable: conexión cortada, respuesta ilegible o inesperada.</summary>
    public sealed record NoAnswer(string Cause) : LegacyReply;
}
