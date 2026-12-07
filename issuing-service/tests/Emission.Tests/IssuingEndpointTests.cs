using System.Net;
using System.Text;
using System.Text.Json;
using Emission.Application;
using Microsoft.AspNetCore.Hosting;
using Microsoft.AspNetCore.Mvc.Testing;
using Microsoft.AspNetCore.TestHost;
using Microsoft.Extensions.DependencyInjection.Extensions;

namespace Emission.Tests;

public class IssuingEndpointTests
{
    private sealed class CapturingLoggerProvider : ILoggerProvider, ISupportExternalScope
    {
        private readonly List<string> _messages = new();
        private IExternalScopeProvider _scopes = new LoggerExternalScopeProvider();

        public void SetScopeProvider(IExternalScopeProvider scopeProvider) => _scopes = scopeProvider;

        public IReadOnlyList<string> Messages
        {
            get
            {
                lock (_messages)
                {
                    return _messages.ToList();
                }
            }
        }

        public ILogger CreateLogger(string categoryName) => new CapturingLogger(this, categoryName);

        public void Dispose()
        {
        }

        private void Add(string message)
        {
            lock (_messages)
            {
                _messages.Add(message);
            }
        }

        private sealed class CapturingLogger : ILogger
        {
            private readonly CapturingLoggerProvider _owner;
            private readonly string _category;

            public CapturingLogger(CapturingLoggerProvider owner, string category)
            {
                _owner = owner;
                _category = category;
            }

            public IDisposable? BeginScope<TState>(TState state)
                where TState : notnull => _owner._scopes.Push(state);

            public bool IsEnabled(LogLevel logLevel) => true;

            public void Log<TState>(
                LogLevel logLevel,
                EventId eventId,
                TState state,
                Exception? exception,
                Func<TState, Exception?, string> formatter)
            {
                var scopes = new List<string>();
                _owner._scopes.ForEachScope(
                    (scope, list) =>
                    {
                        if (scope is IEnumerable<KeyValuePair<string, object>> pairs)
                        {
                            list.AddRange(pairs.Select(p => $"{p.Key}={p.Value}"));
                        }
                    },
                    scopes);
                _owner.Add($"[{_category}] {formatter(state, exception)}{exception} {{{string.Join("; ", scopes)}}}");
            }
        }
    }

    private const string ApiKey = "emision-secreta";

    private sealed class IssuingFactory : WebApplicationFactory<Program>
    {
        public FakeLegacyIssuer Legacy { get; } = new();

        /// <summary>Si es falso, los clientes no presentan la clave de API.</summary>
        public bool SendApiKey { get; init; } = true;

        protected override void ConfigureClient(HttpClient client)
        {
            if (SendApiKey)
            {
                client.DefaultRequestHeaders.Add("X-Api-Key", ApiKey);
            }
        }

        public CapturingLoggerProvider Logs { get; } = new();

        protected override void ConfigureWebHost(IWebHostBuilder builder)
        {
            builder.UseSetting("ISSUING_API_KEY", ApiKey);
            builder.ConfigureLogging(logging => logging.AddProvider(Logs));
            builder.ConfigureTestServices(services =>
            {
                services.RemoveAll<ILegacyIssuer>();
                services.AddSingleton<ILegacyIssuer>(Legacy);
            });
        }
    }

    private static StringContent Body(object payload) =>
        new(JsonSerializer.Serialize(payload), Encoding.UTF8, "application/json");

    private static object ValidPayload(string plate = Samples.Plate, string document = Samples.Document) => new
    {
        externalRef = Samples.ExternalRef,
        plate,
        document,
        vehicleYear = 2020,
        vehicleType = "CAR",
        cityCode = "11001",
        premium = "1200000.00",
        currency = "COP",
    };

    private static async Task<JsonElement> ReadAsync(HttpResponseMessage response)
    {
        var text = await response.Content.ReadAsStringAsync();
        return JsonDocument.Parse(text).RootElement.Clone();
    }

    [Fact]
    public async Task SinLaClaveDeApi_Responde401SinLlamarAlEmisorNiLeerElCuerpo()
    {
        using var factory = new IssuingFactory { SendApiKey = false };
        using var client = factory.CreateClient();

        using var response = await client.PostAsync("/issuing/policies", Body(ValidPayload()));

        Assert.Equal(HttpStatusCode.Unauthorized, response.StatusCode);
        var body = await ReadAsync(response);
        Assert.Equal("UNAUTHORIZED", body.GetProperty("code").GetString());
        Assert.Equal(0, factory.Legacy.FindCalls + factory.Legacy.IssueCalls);
    }

    [Theory]
    [InlineData("otra-clave")]
    [InlineData("emision-secret")]
    [InlineData("emision-secreta-y-mas")]
    public async Task ConUnaClaveDeApiIncorrecta_Responde401(string key)
    {
        using var factory = new IssuingFactory { SendApiKey = false };
        using var client = factory.CreateClient();
        using var request = new HttpRequestMessage(HttpMethod.Post, "/issuing/policies") { Content = Body(ValidPayload()) };
        request.Headers.Add("X-Api-Key", key);

        using var response = await client.SendAsync(request);

        Assert.Equal(HttpStatusCode.Unauthorized, response.StatusCode);
        Assert.Equal(0, factory.Legacy.FindCalls + factory.Legacy.IssueCalls);
    }

    [Fact]
    public async Task ElHealthcheckNoPideLaClaveDeApi()
    {
        using var factory = new IssuingFactory { SendApiKey = false };
        using var client = factory.CreateClient();

        using var response = await client.GetAsync("/healthz");

        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
    }

    [Fact]
    public void SinLaClaveDeApiConfigurada_ElServicioNoArranca()
    {
        using var factory = new WebApplicationFactory<Program>().WithWebHostBuilder(builder =>
        {
            builder.UseSetting("ISSUING_API_KEY", "");
            builder.UseSetting("LEGACY_ISSUER_URL", "http://legacy.test");
        });

        var error = Assert.ThrowsAny<Exception>(() => factory.CreateClient());
        Assert.Contains("ISSUING_API_KEY", error.ToString());
    }

    [Fact]
    public async Task Emitida_Responde200ConElNumeroDePoliza()
    {
        using var factory = new IssuingFactory();
        using var client = factory.CreateClient();
        using var request = new HttpRequestMessage(HttpMethod.Post, "/issuing/policies") { Content = Body(ValidPayload()) };
        request.Headers.Add("X-Correlation-Id", "corr-77");

        using var response = await client.SendAsync(request);

        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        Assert.Equal("corr-77", response.Headers.GetValues("X-Correlation-Id").Single());
        var body = await ReadAsync(response);
        Assert.Equal("ISSUED", body.GetProperty("result").GetString());
        Assert.Equal(Samples.ExternalRef, body.GetProperty("externalRef").GetString());
        Assert.Equal("POL-0B6F", body.GetProperty("policyNumber").GetString());
    }

    [Fact]
    public async Task SinCorrelacionEnLaSolicitudElServicioGeneraUna()
    {
        using var factory = new IssuingFactory();
        using var client = factory.CreateClient();

        using var response = await client.PostAsync("/issuing/policies", Body(ValidPayload()));

        Assert.False(string.IsNullOrWhiteSpace(response.Headers.GetValues("X-Correlation-Id").Single()));
    }

    [Fact]
    public async Task UnaCorrelacionConCaracteresNoPermitidosSeReemplaza()
    {
        using var factory = new IssuingFactory();
        using var client = factory.CreateClient();
        using var request = new HttpRequestMessage(HttpMethod.Post, "/issuing/policies") { Content = Body(ValidPayload()) };
        request.Headers.TryAddWithoutValidation("X-Correlation-Id", "corr con espacios");

        using var response = await client.SendAsync(request);

        var returned = response.Headers.GetValues("X-Correlation-Id").Single();
        Assert.NotEqual("corr con espacios", returned);
        Assert.True(Guid.TryParse(returned, out _));
    }

    [Fact]
    public async Task RC05_UnReintentoConLaMismaReferenciaDevuelveLaMismaPolizaYNoEmiteOtra()
    {
        using var factory = new IssuingFactory();
        using var client = factory.CreateClient();

        using var first = await client.PostAsync("/issuing/policies", Body(ValidPayload()));
        using var second = await client.PostAsync("/issuing/policies", Body(ValidPayload()));

        Assert.Equal(HttpStatusCode.OK, second.StatusCode);
        Assert.Equal(
            (await ReadAsync(first)).GetProperty("policyNumber").GetString(),
            (await ReadAsync(second)).GetProperty("policyNumber").GetString());
        Assert.Equal(1, factory.Legacy.IssueCalls);
    }

    [Fact]
    public async Task LaPlacaYElDocumentoSeNormalizanAntesDeLlegarAlEmisor()
    {
        using var factory = new IssuingFactory();
        string? seenPlate = null;
        string? seenDocument = null;
        factory.Legacy.OnIssue = (request, _) =>
        {
            seenPlate = request.Plate.Reveal();
            seenDocument = request.Document.Reveal();
            return Task.FromResult<LegacyReply>(new LegacyReply.Policy("POL-N"));
        };
        using var client = factory.CreateClient();

        using var response = await client.PostAsync(
            "/issuing/policies",
            Body(ValidPayload(plate: " abc-123 ", document: "1.234.567-890")));

        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        Assert.Equal("ABC123", seenPlate);
        Assert.Equal("1234567890", seenDocument);
    }

    [Fact]
    public async Task ErrorDeNegocio_Responde422ConSuCodigo()
    {
        using var factory = new IssuingFactory();
        factory.Legacy.OnIssue = (_, _) => Task.FromResult<LegacyReply>(
            new LegacyReply.Rejected("ISSUER_BUSINESS_ERROR", "el emisor legado rechazó la solicitud"));
        using var client = factory.CreateClient();

        using var response = await client.PostAsync("/issuing/policies", Body(ValidPayload()));

        Assert.Equal(HttpStatusCode.UnprocessableEntity, response.StatusCode);
        Assert.Equal("application/problem+json", response.Content.Headers.ContentType?.MediaType);
        var body = await ReadAsync(response);
        Assert.Equal("ISSUER_BUSINESS_ERROR", body.GetProperty("code").GetString());
        Assert.Equal("el emisor legado rechazó la solicitud", body.GetProperty("detail").GetString());
        Assert.Equal(422, body.GetProperty("status").GetInt32());
        Assert.False(string.IsNullOrWhiteSpace(body.GetProperty("correlationId").GetString()));
    }

    [Fact]
    public async Task ErrorTecnico_Responde503()
    {
        using var factory = new IssuingFactory();
        factory.Legacy.OnIssue = (_, _) => Task.FromResult<LegacyReply>(
            new LegacyReply.TechnicalFailure("el emisor legado tuvo una falla técnica"));
        using var client = factory.CreateClient();

        using var response = await client.PostAsync("/issuing/policies", Body(ValidPayload()));

        Assert.Equal(HttpStatusCode.ServiceUnavailable, response.StatusCode);
        var body = await ReadAsync(response);
        Assert.Equal("ISSUER_TECHNICAL_ERROR", body.GetProperty("code").GetString());
        Assert.Equal("el emisor legado tuvo una falla técnica", body.GetProperty("detail").GetString());
    }

    [Fact]
    public async Task ResultadoDesconocido_Responde504ConLaReferencia()
    {
        using var factory = new IssuingFactory();
        factory.Legacy.OnIssue = (_, _) => Task.FromResult<LegacyReply>(new LegacyReply.NoAnswer("sin respuesta"));
        using var client = factory.CreateClient();

        using var response = await client.PostAsync("/issuing/policies", Body(ValidPayload()));

        Assert.Equal(HttpStatusCode.GatewayTimeout, response.StatusCode);
        var body = await ReadAsync(response);
        Assert.Equal("ISSUER_RESULT_UNKNOWN", body.GetProperty("code").GetString());
        Assert.Equal(Samples.ExternalRef, body.GetProperty("externalRef").GetString());
    }

    [Fact]
    public async Task SolicitudInvalida_Responde422ConSolicitudInvalida()
    {
        using var factory = new IssuingFactory();
        using var client = factory.CreateClient();
        var payload = new
        {
            externalRef = Samples.ExternalRef,
            plate = Samples.Plate,
            document = Samples.Document,
            vehicleYear = 2020,
            vehicleType = "BOAT",
            cityCode = "11001",
            premium = "1200000.00",
            currency = "COP",
        };

        using var response = await client.PostAsync("/issuing/policies", Body(payload));

        Assert.Equal(HttpStatusCode.UnprocessableEntity, response.StatusCode);
        Assert.Equal("SolicitudInválida", (await ReadAsync(response)).GetProperty("code").GetString());
        Assert.Equal(0, factory.Legacy.FindCalls);
    }

    [Theory]
    [InlineData("no es json")]
    [InlineData("")]
    [InlineData("[1,2,3]")]
    public async Task UnCuerpoQueNoEsUnaSolicitudEsSolicitudInvalida(string raw)
    {
        using var factory = new IssuingFactory();
        using var client = factory.CreateClient();
        using var content = new StringContent(raw, Encoding.UTF8, "application/json");

        using var response = await client.PostAsync("/issuing/policies", content);

        Assert.Equal(HttpStatusCode.UnprocessableEntity, response.StatusCode);
        Assert.Equal("SolicitudInválida", (await ReadAsync(response)).GetProperty("code").GetString());
    }

    [Fact]
    public async Task RC10_NiLosLogsNiLasRespuestasLlevanLaPlacaNiElDocumentoEnClaro()
    {
        using var factory = new IssuingFactory();
        factory.Legacy.OnIssue = (request, _) => Task.FromResult<LegacyReply>(new LegacyReply.Rejected(
            "ISSUER_BUSINESS_ERROR",
            $"placa {request.Plate.Reveal()} y documento {request.Document.Reveal()} no válidos"));
        using var client = factory.CreateClient();

        using var rejected = await client.PostAsync("/issuing/policies", Body(ValidPayload()));
        factory.Legacy.OnIssue = (_, _) => Task.FromResult<LegacyReply>(
            new LegacyReply.NoAnswer($"error con {Samples.Plate}"));
        using var unknown = await client.PostAsync("/issuing/policies", Body(ValidPayload()));

        foreach (var text in new[]
        {
            await rejected.Content.ReadAsStringAsync(),
            await unknown.Content.ReadAsStringAsync(),
        }.Concat(factory.Logs.Messages))
        {
            Assert.DoesNotContain(Samples.Plate, text);
            Assert.DoesNotContain(Samples.Document, text);
        }

        Assert.NotEmpty(factory.Logs.Messages);
    }

    [Fact]
    public async Task Healthz_Responde200()
    {
        using var factory = new IssuingFactory();
        using var client = factory.CreateClient();

        using var response = await client.GetAsync("/healthz");

        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
    }

    [Fact]
    public async Task TodaLineaDeLogDeLaEmisionLlevaElCorrelationIdYLaExternalRef()
    {
        using var factory = new IssuingFactory();
        using var client = factory.CreateClient();
        using var request = new HttpRequestMessage(HttpMethod.Post, "/issuing/policies") { Content = Body(ValidPayload()) };
        request.Headers.Add("X-Correlation-Id", "corr-log-1");

        using var response = await client.SendAsync(request);

        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        var lines = factory.Logs.Messages.Where(m => m.StartsWith("[Emission.", StringComparison.Ordinal)).ToList();
        Assert.NotEmpty(lines);
        Assert.All(lines, line => Assert.Contains("correlationId=corr-log-1", line));
        Assert.Contains(lines, line => line.Contains($"externalRef={Samples.ExternalRef}", StringComparison.Ordinal));
    }

    [Fact]
    public async Task UnaSolicitudInvalidaTambienDejaElCorrelationIdEnElLog()
    {
        using var factory = new IssuingFactory();
        using var client = factory.CreateClient();
        using var request = new HttpRequestMessage(HttpMethod.Post, "/issuing/policies")
        {
            Content = Body(ValidPayload(document: "ÑÑ")),
        };
        request.Headers.Add("X-Correlation-Id", "corr-log-2");

        using var response = await client.SendAsync(request);

        Assert.Equal(HttpStatusCode.UnprocessableEntity, response.StatusCode);
        var lines = factory.Logs.Messages.Where(m => m.StartsWith("[Emission.", StringComparison.Ordinal)).ToList();
        Assert.NotEmpty(lines);
        Assert.All(lines, line => Assert.Contains("correlationId=corr-log-2", line));
    }
}
