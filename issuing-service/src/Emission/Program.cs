using Emission.Adapters.In;
using Emission.Adapters.Out;
using Emission.Application;

var builder = WebApplication.CreateBuilder(args);

// Logs en JSON, como el orquestador, con los scopes (correlationId, externalRef) en cada línea.
builder.Logging.AddJsonConsole(options =>
{
    options.IncludeScopes = true;
    options.UseUtcTimestamp = true;
    options.TimestampFormat = "yyyy-MM-dd'T'HH:mm:ss.fff'Z' ";
});

// El emisor legado no tiene plazo propio en el cliente HTTP: lo fija el caso de uso (8 s en total).
builder.Services.AddHttpClient<ILegacyIssuer, LegacyIssuerClient>((services, client) =>
{
    var url = services.GetRequiredService<IConfiguration>()["LEGACY_ISSUER_URL"];
    if (string.IsNullOrWhiteSpace(url))
    {
        throw new InvalidOperationException("Falta LEGACY_ISSUER_URL (URL del emisor legado).");
    }

    client.BaseAddress = new Uri(url.TrimEnd('/') + "/");
    client.Timeout = Timeout.InfiniteTimeSpan;
});
builder.Services.AddSingleton(TimeProvider.System);
builder.Services.AddSingleton(new IssuanceOptions(IssuanceOptions.DefaultTimeout));
builder.Services.AddScoped<IssuePolicyService>();

var app = builder.Build();

// El servicio no arranca sin la clave con la que reconoce al orquestador (Contratos de API, 5.1).
// Se lee después de Build para ver también los valores que fijan las pruebas.
if (string.IsNullOrWhiteSpace(app.Configuration[IssuingEndpoint.ApiKeySetting]))
{
    throw new InvalidOperationException($"Falta {IssuingEndpoint.ApiKeySetting} (clave de API del orquestador).");
}

app.UseCorrelation();
app.MapIssuing();
app.Run();

/// <summary>Visible para que las pruebas levanten el servicio completo.</summary>
public partial class Program
{
}
