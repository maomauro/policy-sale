using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.Json.Serialization;
using Emission.Application;
using Emission.Domain;

namespace Emission.Adapters.In;

/// <summary>
/// <c>POST /issuing/policies</c> (Contratos de API, 5.1). El código HTTP decide el resultado:
/// 200 Emitida, 422 ErrorDeNegocio, 503 ErrorTécnico y 504 ResultadoDesconocido.
/// </summary>
public static class IssuingEndpoint
{
    public const string CorrelationHeader = "X-Correlation-Id";

    /// <summary>Cabecera con la clave de API del orquestador y variable de entorno que la fija.</summary>
    public const string ApiKeyHeader = "X-Api-Key";

    public const string ApiKeySetting = "ISSUING_API_KEY";

    private const int MaxCorrelationLength = 64;

    private const string CorrelationItem = "Emission.CorrelationId";

    /// <summary>
    /// Fija el correlation-id de cada solicitud (Contratos de API, sección 1) antes de llegar al
    /// endpoint y lo deja como scope de log: así lo llevan también las líneas del framework y
    /// las del cliente HTTP hacia el emisor, no solo las que escribimos nosotros.
    /// </summary>
    public static IApplicationBuilder UseCorrelation(this IApplicationBuilder app) =>
        app.Use(async (http, next) =>
        {
            var correlationId = ReadCorrelationId(http);
            http.Items[CorrelationItem] = correlationId;
            http.Response.Headers[CorrelationHeader] = correlationId;

            var log = http.RequestServices.GetRequiredService<ILoggerFactory>().CreateLogger("Emission.Correlation");
            using (log.BeginScope(new Dictionary<string, object> { ["correlationId"] = correlationId }))
            {
                await next(http);
            }
        });

    public static IEndpointRouteBuilder MapIssuing(this IEndpointRouteBuilder routes)
    {
        routes.MapPost("/issuing/policies", HandleAsync).AddEndpointFilter(RequireApiKeyAsync);
        routes.MapGet("/healthz", () => Results.Ok(new { status = "ok" }));
        return routes;
    }

    /// <summary>
    /// Deja pasar solo a quien presenta la clave de API del orquestador. Se comprueba antes de
    /// leer el cuerpo y en tiempo constante; la clave nunca se escribe en los logs. /healthz queda
    /// abierto: lo usa el healthcheck de Compose y no expone nada.
    /// </summary>
    private static async ValueTask<object?> RequireApiKeyAsync(
        EndpointFilterInvocationContext context,
        EndpointFilterDelegate next)
    {
        var http = context.HttpContext;
        var expected = http.RequestServices.GetRequiredService<IConfiguration>()[ApiKeySetting] ?? string.Empty;
        var supplied = http.Request.Headers[ApiKeyHeader].ToString();

        var valid = expected.Length > 0
            && CryptographicOperations.FixedTimeEquals(Encoding.UTF8.GetBytes(supplied), Encoding.UTF8.GetBytes(expected));
        if (valid)
        {
            return await next(context);
        }

        var correlationId = http.Items[CorrelationItem] as string ?? ReadCorrelationId(http);
        return Problem(
            StatusCodes.Status401Unauthorized,
            "UNAUTHORIZED",
            "No autorizado",
            "falta la clave de API o no es válida",
            null,
            correlationId);
    }

    private static async Task<IResult> HandleAsync(
        HttpContext http,
        IssuePolicyService service,
        CancellationToken cancellationToken)
    {
        var correlationId = http.Items[CorrelationItem] as string ?? ReadCorrelationId(http);

        var dto = await ReadBodyAsync(http, cancellationToken);
        if (dto is null)
        {
            return Problem(
                StatusCodes.Status422UnprocessableEntity,
                IssuanceCodes.InvalidRequest,
                "Solicitud inválida",
                "el cuerpo no es un JSON válido",
                null,
                correlationId);
        }

        var request = new IssuanceRequest(
            (dto.ExternalRef ?? string.Empty).Trim(),
            new SensitiveText(Normalizer.Normalize(dto.Plate), visibleTail: 3),
            new SensitiveText(Normalizer.Normalize(dto.Document)),
            dto.VehicleYear,
            (dto.VehicleType ?? string.Empty).Trim(),
            (dto.CityCode ?? string.Empty).Trim(),
            (dto.Premium ?? string.Empty).Trim(),
            (dto.Currency ?? string.Empty).Trim(),
            correlationId);

        var outcome = await service.IssueAsync(request, cancellationToken);
        return outcome switch
        {
            Issued issued => Results.Json(new IssuedBody("ISSUED", issued.ExternalRef, issued.PolicyNumber)),
            BusinessError business => Problem(
                StatusCodes.Status422UnprocessableEntity,
                business.Code,
                "Error de negocio",
                business.Message,
                null,
                correlationId),
            TechnicalError technical => Problem(
                StatusCodes.Status503ServiceUnavailable,
                IssuanceCodes.TechnicalError,
                "Error técnico del emisor",
                technical.Cause,
                null,
                correlationId),
            UnknownResult unknown => Problem(
                StatusCodes.Status504GatewayTimeout,
                IssuanceCodes.ResultUnknown,
                "Resultado desconocido",
                "no se sabe si la póliza se emitió; reintentar con la misma externalRef",
                unknown.ExternalRef,
                correlationId),
            _ => Problem(
                StatusCodes.Status500InternalServerError,
                "INTERNAL_ERROR",
                "Error interno",
                "resultado de emisión no reconocido",
                null,
                correlationId),
        };
    }

    private static async Task<IssueRequestDto?> ReadBodyAsync(HttpContext http, CancellationToken cancellationToken)
    {
        try
        {
            return await http.Request.ReadFromJsonAsync<IssueRequestDto>(cancellationToken);
        }
        catch (Exception ex) when (ex is JsonException or InvalidOperationException or BadHttpRequestException)
        {
            return null;
        }
    }

    private static string ReadCorrelationId(HttpContext http)
    {
        var value = http.Request.Headers[CorrelationHeader].ToString().Trim();
        var usable = value.Length > 0
            && value.Length <= MaxCorrelationLength
            && value.All(IsAllowedCorrelationChar);
        return usable ? value : Guid.NewGuid().ToString();
    }

    private static bool IsAllowedCorrelationChar(char c) =>
        c is (>= 'A' and <= 'Z') or (>= 'a' and <= 'z') or (>= '0' and <= '9') or '.' or '_' or '-';

    private static IResult Problem(
        int status,
        string code,
        string title,
        string detail,
        string? externalRef,
        string correlationId) =>
        Results.Json(
            new ProblemBody("about:blank", title, status, code, detail, correlationId, externalRef),
            contentType: "application/problem+json",
            statusCode: status);

    private sealed record IssuedBody(string Result, string ExternalRef, string PolicyNumber);

    private sealed record ProblemBody(
        string Type,
        string Title,
        int Status,
        string Code,
        string Detail,
        string CorrelationId,
        [property: JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingNull)] string? ExternalRef);

    private sealed record IssueRequestDto(
        string? ExternalRef,
        string? Plate,
        string? Document,
        int VehicleYear,
        string? VehicleType,
        string? CityCode,
        string? Premium,
        string? Currency);
}
