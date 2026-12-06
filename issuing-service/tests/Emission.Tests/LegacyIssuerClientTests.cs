using System.Net;
using System.Text;
using System.Text.Json;
using Emission.Adapters.Out;
using Emission.Application;

namespace Emission.Tests;

public class LegacyIssuerClientTests
{
    private sealed class StubHandler : HttpMessageHandler
    {
        private readonly Func<HttpRequestMessage, Task<HttpResponseMessage>> _respond;

        public StubHandler(Func<HttpRequestMessage, Task<HttpResponseMessage>> respond)
        {
            _respond = respond;
        }

        public List<(HttpMethod Method, string Uri, string Body, string? Correlation)> Calls { get; } = new();

        protected override async Task<HttpResponseMessage> SendAsync(
            HttpRequestMessage request,
            CancellationToken cancellationToken)
        {
            var body = request.Content is null ? string.Empty : await request.Content.ReadAsStringAsync(cancellationToken);
            var correlation = request.Headers.TryGetValues("X-Correlation-Id", out var values) ? values.First() : null;
            Calls.Add((request.Method, request.RequestUri!.ToString(), body, correlation));
            return await _respond(request);
        }
    }

    private static HttpResponseMessage Json(HttpStatusCode status, string body) =>
        new(status) { Content = new StringContent(body, Encoding.UTF8, "application/json") };

    private static (LegacyIssuerClient Client, StubHandler Handler) Build(
        Func<HttpRequestMessage, Task<HttpResponseMessage>> respond)
    {
        var handler = new StubHandler(respond);
        var http = new HttpClient(handler) { BaseAddress = new Uri("http://legacy.test/") };
        return (new LegacyIssuerClient(http), handler);
    }

    [Theory]
    [InlineData(HttpStatusCode.Created)]
    [InlineData(HttpStatusCode.OK)]
    public async Task Emitir_ConPolizaEsPolicy(HttpStatusCode status)
    {
        var (client, _) = Build(_ => Task.FromResult(Json(status, """{"policyNumber":"POL-1"}""")));

        var reply = await client.IssueAsync(Samples.Request(), CancellationToken.None);

        Assert.Equal("POL-1", Assert.IsType<LegacyReply.Policy>(reply).PolicyNumber);
    }

    [Fact]
    public async Task Emitir_EnviaLosDatosDeLaPolizaYLaCorrelacion()
    {
        var (client, handler) = Build(_ => Task.FromResult(Json(HttpStatusCode.Created, """{"policyNumber":"POL-1"}""")));

        await client.IssueAsync(Samples.Request(), CancellationToken.None);

        var call = Assert.Single(handler.Calls);
        Assert.Equal(HttpMethod.Post, call.Method);
        Assert.Equal("http://legacy.test/legacy-issuer/policies", call.Uri);
        Assert.Equal("corr-1", call.Correlation);
        using var doc = JsonDocument.Parse(call.Body);
        var root = doc.RootElement;
        Assert.Equal(Samples.ExternalRef, root.GetProperty("externalRef").GetString());
        Assert.Equal(Samples.Plate, root.GetProperty("plate").GetString());
        Assert.Equal(Samples.Document, root.GetProperty("document").GetString());
        Assert.Equal(2020, root.GetProperty("vehicleYear").GetInt32());
        Assert.Equal("1200000.00", root.GetProperty("premium").GetString());
    }

    [Theory]
    [InlineData(HttpStatusCode.UnprocessableEntity)]
    [InlineData(HttpStatusCode.BadRequest)]
    public async Task Emitir_ConRechazoEsRejectedConSuCodigo(HttpStatusCode status)
    {
        var (client, _) = Build(_ => Task.FromResult(Json(
            status,
            """{"code":"ISSUER_BUSINESS_ERROR","detail":"el emisor legado rechazó la solicitud"}""")));

        var reply = await client.IssueAsync(Samples.Request(), CancellationToken.None);

        var rejected = Assert.IsType<LegacyReply.Rejected>(reply);
        Assert.Equal("ISSUER_BUSINESS_ERROR", rejected.Code);
        Assert.Equal("el emisor legado rechazó la solicitud", rejected.Message);
    }

    [Fact]
    public async Task Emitir_ConRechazoSinCuerpoUsaElCodigoGenerico()
    {
        var (client, _) = Build(_ => Task.FromResult(new HttpResponseMessage(HttpStatusCode.UnprocessableEntity)));

        var reply = await client.IssueAsync(Samples.Request(), CancellationToken.None);

        Assert.Equal("ISSUER_BUSINESS_ERROR", Assert.IsType<LegacyReply.Rejected>(reply).Code);
    }

    [Fact]
    public async Task Emitir_Con503EsFallaTecnica()
    {
        var (client, _) = Build(_ => Task.FromResult(Json(
            HttpStatusCode.ServiceUnavailable,
            """{"code":"ISSUER_TECHNICAL_ERROR","detail":"el emisor legado tuvo una falla técnica"}""")));

        var reply = await client.IssueAsync(Samples.Request(), CancellationToken.None);

        Assert.Equal(
            "el emisor legado tuvo una falla técnica",
            Assert.IsType<LegacyReply.TechnicalFailure>(reply).Cause);
    }

    [Theory]
    [InlineData(HttpStatusCode.InternalServerError)]
    [InlineData(HttpStatusCode.BadGateway)]
    [InlineData(HttpStatusCode.Forbidden)]
    public async Task Emitir_ConCualquierOtraRespuestaNoSeSabeSiEmitio(HttpStatusCode status)
    {
        var (client, _) = Build(_ => Task.FromResult(new HttpResponseMessage(status)));

        var reply = await client.IssueAsync(Samples.Request(), CancellationToken.None);

        Assert.IsType<LegacyReply.NoAnswer>(reply);
    }

    [Fact]
    public async Task Emitir_ConConexionCortadaNoSeSabeSiEmitio()
    {
        var (client, _) = Build(_ => throw new HttpRequestException("conexión cortada"));

        var reply = await client.IssueAsync(Samples.Request(), CancellationToken.None);

        var none = Assert.IsType<LegacyReply.NoAnswer>(reply);
        Assert.DoesNotContain("conexión cortada", none.Cause);
    }

    [Theory]
    [InlineData("")]
    [InlineData("no es json")]
    [InlineData("""{"policyNumber":""}""")]
    [InlineData("""{"otro":"valor"}""")]
    public async Task Emitir_ConCuerpo201IlegibleNoSeSabeSiEmitio(string body)
    {
        var (client, _) = Build(_ => Task.FromResult(Json(HttpStatusCode.Created, body)));

        var reply = await client.IssueAsync(Samples.Request(), CancellationToken.None);

        Assert.IsType<LegacyReply.NoAnswer>(reply);
    }

    [Fact]
    public async Task Consultar_ConPolizaLaDevuelve()
    {
        var (client, handler) = Build(_ => Task.FromResult(Json(HttpStatusCode.OK, """{"policyNumber":"POL-9"}""")));

        var reply = await client.FindAsync(Samples.Request(), CancellationToken.None);

        Assert.Equal("POL-9", Assert.IsType<LegacyReply.Policy>(reply).PolicyNumber);
        var call = Assert.Single(handler.Calls);
        Assert.Equal(HttpMethod.Get, call.Method);
        Assert.Equal(
            $"http://legacy.test/legacy-issuer/policies?externalRef={Samples.ExternalRef}",
            call.Uri);
    }

    [Fact]
    public async Task Consultar_Con404NoHayPoliza()
    {
        var (client, _) = Build(_ => Task.FromResult(new HttpResponseMessage(HttpStatusCode.NotFound)));

        var reply = await client.FindAsync(Samples.Request(), CancellationToken.None);

        Assert.IsType<LegacyReply.NotFound>(reply);
    }

    [Fact]
    public async Task Consultar_ConUnaRespuestaInesperadaNoSeEmiteAciegas()
    {
        var (client, _) = Build(_ => Task.FromResult(new HttpResponseMessage(HttpStatusCode.BadRequest)));

        var reply = await client.FindAsync(Samples.Request(), CancellationToken.None);

        Assert.IsType<LegacyReply.NoAnswer>(reply);
    }

    [Fact]
    public async Task Consultar_ConConexionCortadaNoSeSabe()
    {
        var (client, _) = Build(_ => throw new HttpRequestException("caído"));

        var reply = await client.FindAsync(Samples.Request(), CancellationToken.None);

        Assert.IsType<LegacyReply.NoAnswer>(reply);
    }

    private sealed class HangingHandler : HttpMessageHandler
    {
        protected override async Task<HttpResponseMessage> SendAsync(
            HttpRequestMessage request,
            CancellationToken cancellationToken)
        {
            await Task.Delay(Timeout.Infinite, cancellationToken);
            return new HttpResponseMessage(HttpStatusCode.OK);
        }
    }

    [Fact]
    public async Task LaCancelacionSePropagaYNoSeConvierteEnRespuesta()
    {
        var http = new HttpClient(new HangingHandler()) { BaseAddress = new Uri("http://legacy.test/") };
        var client = new LegacyIssuerClient(http);
        using var cts = new CancellationTokenSource(TimeSpan.FromMilliseconds(50));

        await Assert.ThrowsAnyAsync<OperationCanceledException>(
            () => client.IssueAsync(Samples.Request(), cts.Token));
    }
}
