using System.Net;
using System.Text.Json;
using Emission.Application;
using Emission.Domain;

namespace Emission.Adapters.Out;

/// <summary>
/// Llama al emisor legado por HTTP y traduce sus respuestas a <see cref="LegacyReply"/>.
/// No tiene plazo propio: lo fija el caso de uso con el token de cancelación.
/// </summary>
public sealed class LegacyIssuerClient : ILegacyIssuer
{
    private const string CorrelationHeader = "X-Correlation-Id";
    private const string PoliciesPath = "legacy-issuer/policies";
    private const int MaxText = 200;

    private readonly HttpClient _http;

    public LegacyIssuerClient(HttpClient http)
    {
        _http = http;
    }

    public async Task<LegacyReply> FindAsync(IssuanceRequest request, CancellationToken cancellationToken)
    {
        var uri = $"{PoliciesPath}?externalRef={Uri.EscapeDataString(request.ExternalRef)}";
        using var message = new HttpRequestMessage(HttpMethod.Get, uri);
        AddCorrelation(message, request);

        try
        {
            using var response = await _http.SendAsync(message, cancellationToken);
            var body = await response.Content.ReadAsStringAsync(cancellationToken);
            return response.StatusCode switch
            {
                HttpStatusCode.OK => ParsePolicy(body),
                HttpStatusCode.NotFound => new LegacyReply.NotFound(),
                HttpStatusCode.ServiceUnavailable => Technical(body),
                _ => Unexpected(response.StatusCode),
            };
        }
        catch (Exception ex) when (ex is HttpRequestException or IOException)
        {
            return new LegacyReply.NoAnswer("sin respuesta del emisor legado");
        }
    }

    public async Task<LegacyReply> IssueAsync(IssuanceRequest request, CancellationToken cancellationToken)
    {
        // La placa y el documento viajan en claro solo en esta llamada y no se guardan (ADR-0007).
        var payload = new LegacyIssueBody(
            request.ExternalRef,
            request.Plate.Reveal(),
            request.Document.Reveal(),
            request.VehicleYear,
            request.VehicleType,
            request.CityCode,
            request.Premium,
            request.Currency);

        using var message = new HttpRequestMessage(HttpMethod.Post, PoliciesPath)
        {
            Content = JsonContent.Create(payload),
        };
        AddCorrelation(message, request);

        try
        {
            using var response = await _http.SendAsync(message, cancellationToken);
            var body = await response.Content.ReadAsStringAsync(cancellationToken);
            return response.StatusCode switch
            {
                HttpStatusCode.OK or HttpStatusCode.Created => ParsePolicy(body),
                HttpStatusCode.BadRequest or HttpStatusCode.UnprocessableEntity => Rejected(body),
                HttpStatusCode.ServiceUnavailable => Technical(body),
                _ => Unexpected(response.StatusCode),
            };
        }
        catch (Exception ex) when (ex is HttpRequestException or IOException)
        {
            // Conexión cortada o caída: no se sabe si el emisor alcanzó a emitir.
            return new LegacyReply.NoAnswer("sin respuesta del emisor legado");
        }
    }

    private static void AddCorrelation(HttpRequestMessage message, IssuanceRequest request)
    {
        if (!string.IsNullOrWhiteSpace(request.CorrelationId))
        {
            message.Headers.TryAddWithoutValidation(CorrelationHeader, request.CorrelationId);
        }
    }

    private static LegacyReply ParsePolicy(string body)
    {
        try
        {
            using var doc = JsonDocument.Parse(body);
            if (doc.RootElement.ValueKind == JsonValueKind.Object
                && doc.RootElement.TryGetProperty("policyNumber", out var number)
                && number.ValueKind == JsonValueKind.String
                && !string.IsNullOrWhiteSpace(number.GetString()))
            {
                return new LegacyReply.Policy(number.GetString()!.Trim());
            }
        }
        catch (JsonException)
        {
            // Se trata igual que un cuerpo sin número de póliza.
        }

        return new LegacyReply.NoAnswer("respuesta del emisor legado ilegible o sin número de póliza");
    }

    private static LegacyReply Rejected(string body)
    {
        var (code, detail) = ReadProblem(body, IssuanceCodes.BusinessError);
        return new LegacyReply.Rejected(code, detail);
    }

    private static LegacyReply Technical(string body)
    {
        var (_, detail) = ReadProblem(body, IssuanceCodes.TechnicalError);
        return new LegacyReply.TechnicalFailure(
            detail.Length > 0 ? detail : "el emisor legado tuvo una falla técnica");
    }

    // Cualquier otra respuesta no permite saber si la póliza se emitió.
    private static LegacyReply Unexpected(HttpStatusCode status) =>
        new LegacyReply.NoAnswer($"respuesta inesperada del emisor legado: HTTP {(int)status}");

    private static (string Code, string Detail) ReadProblem(string body, string fallbackCode)
    {
        try
        {
            using var doc = JsonDocument.Parse(body);
            var root = doc.RootElement;
            if (root.ValueKind != JsonValueKind.Object)
            {
                return (fallbackCode, string.Empty);
            }

            var code = ReadString(root, "code");
            var detail = ReadString(root, "detail");
            return (string.IsNullOrWhiteSpace(code) ? fallbackCode : code, Truncate(detail));
        }
        catch (JsonException)
        {
            return (fallbackCode, string.Empty);
        }
    }

    private static string ReadString(JsonElement root, string name) =>
        root.TryGetProperty(name, out var value) && value.ValueKind == JsonValueKind.String
            ? value.GetString() ?? string.Empty
            : string.Empty;

    private static string Truncate(string text)
    {
        var trimmed = text.Trim();
        return trimmed.Length <= MaxText ? trimmed : trimmed[..MaxText];
    }

    private sealed record LegacyIssueBody(
        string ExternalRef,
        string Plate,
        string Document,
        int VehicleYear,
        string VehicleType,
        string CityCode,
        string Premium,
        string Currency);
}
