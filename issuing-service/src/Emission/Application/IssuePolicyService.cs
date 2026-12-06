using Emission.Domain;

namespace Emission.Application;

/// <summary>Plazo total que el servicio espera al emisor legado por solicitud (ADR-0005).</summary>
public sealed record IssuanceOptions(TimeSpan Timeout)
{
    /// <summary>8 s: menos que los 10 s que espera el orquestador, para alcanzar a responder.</summary>
    public static readonly TimeSpan DefaultTimeout = TimeSpan.FromSeconds(8);
}

/// <summary>
/// Caso de uso: emitir la póliza. Valida, consulta al emisor por <c>ExternalRef</c> antes de
/// emitir (RC-05) y traduce lo que responda a uno de los cuatro resultados tipados. No guarda
/// estado ni decide reglas de negocio: eso es del orquestador (ADR-0002).
/// </summary>
public sealed class IssuePolicyService
{
    private readonly ILegacyIssuer _legacy;
    private readonly TimeProvider _clock;
    private readonly IssuanceOptions _options;
    private readonly ILogger<IssuePolicyService> _log;

    public IssuePolicyService(
        ILegacyIssuer legacy,
        TimeProvider clock,
        IssuanceOptions options,
        ILogger<IssuePolicyService> log)
    {
        _legacy = legacy;
        _clock = clock;
        _options = options;
        _log = log;
    }

    public async Task<IssuanceOutcome> IssueAsync(IssuanceRequest request, CancellationToken cancellationToken)
    {
        var problem = RequestValidator.Validate(request, _clock.GetUtcNow().Year);
        if (problem is not null)
        {
            _log.LogWarning(
                "Solicitud de emisión inválida: {Problem} (externalRef={ExternalRef}, correlationId={CorrelationId})",
                problem,
                request.ExternalRef,
                request.CorrelationId);
            return new BusinessError(IssuanceCodes.InvalidRequest, problem);
        }

        // Desde aquí, cada línea de log de esta emisión (incluidas las del cliente HTTP) lleva la externalRef.
        using var scope = _log.BeginScope(new Dictionary<string, object> { ["externalRef"] = request.ExternalRef });

        using var deadline = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken);
        deadline.CancelAfter(_options.Timeout);

        IssuanceOutcome outcome;
        try
        {
            outcome = await RunAsync(request, deadline.Token);
        }
        catch (OperationCanceledException) when (!cancellationToken.IsCancellationRequested)
        {
            // Venció el plazo: no se sabe si el emisor alcanzó a emitir. Nunca es un fallo.
            outcome = new UnknownResult(request.ExternalRef, "se agotó el tiempo de espera del emisor legado");
        }

        _log.LogInformation(
            "Emisión {Outcome} (externalRef={ExternalRef}, plate={Plate}, correlationId={CorrelationId})",
            outcome.GetType().Name,
            request.ExternalRef,
            request.Plate,
            request.CorrelationId);
        return outcome;
    }

    private async Task<IssuanceOutcome> RunAsync(IssuanceRequest request, CancellationToken cancellationToken)
    {
        // Antes de emitir se pregunta por la referencia: si la póliza ya existe (un intento anterior
        // llegó al emisor aunque su respuesta se perdió), se devuelve esa y no se emite otra.
        var existing = await _legacy.FindAsync(request, cancellationToken);
        switch (existing)
        {
            case LegacyReply.Policy found:
                return new Issued(request.ExternalRef, found.PolicyNumber);
            case LegacyReply.NotFound:
                break;
            default:
                return Failure(request, existing);
        }

        var issued = await _legacy.IssueAsync(request, cancellationToken);
        return issued switch
        {
            LegacyReply.Policy created => new Issued(request.ExternalRef, created.PolicyNumber),
            LegacyReply.Rejected rejected => new BusinessError(
                string.IsNullOrWhiteSpace(rejected.Code) ? IssuanceCodes.BusinessError : rejected.Code,
                Redact(request, rejected.Message)),
            _ => Failure(request, issued),
        };
    }

    private static IssuanceOutcome Failure(IssuanceRequest request, LegacyReply reply) => reply switch
    {
        LegacyReply.TechnicalFailure technical => new TechnicalError(Redact(request, technical.Cause)),
        LegacyReply.NoAnswer none => new UnknownResult(request.ExternalRef, Redact(request, none.Cause)),
        _ => new UnknownResult(request.ExternalRef, "respuesta inesperada del emisor legado"),
    };

    /// <summary>Un texto que vino del emisor no puede devolver la placa ni el documento en claro.</summary>
    private static string Redact(IssuanceRequest request, string text) =>
        request.Document.Redact(request.Plate.Redact(text));
}
