using Emission.Application;
using Emission.Domain;
using Microsoft.Extensions.Logging.Abstractions;

namespace Emission.Tests;

public class IssuePolicyServiceTests
{
    private static IssuePolicyService Service(FakeLegacyIssuer legacy, TimeSpan? timeout = null) =>
        new(
            legacy,
            TimeProvider.System,
            new IssuanceOptions(timeout ?? TimeSpan.FromSeconds(5)),
            NullLogger<IssuePolicyService>.Instance);

    [Fact]
    public async Task Emitida_CuandoElEmisorCreaLaPoliza()
    {
        var legacy = new FakeLegacyIssuer();

        var outcome = await Service(legacy).IssueAsync(Samples.Request(), CancellationToken.None);

        var issued = Assert.IsType<Issued>(outcome);
        Assert.Equal(Samples.ExternalRef, issued.ExternalRef);
        Assert.Equal("POL-0B6F", issued.PolicyNumber);
        Assert.Equal(1, legacy.IssueCalls);
    }

    [Fact]
    public async Task RC05_SiLaPolizaYaExisteDevuelveEsaYNoEmiteOtra()
    {
        var legacy = new FakeLegacyIssuer();
        legacy.Seed(Samples.ExternalRef, "POL-EXISTENTE");

        var outcome = await Service(legacy).IssueAsync(Samples.Request(), CancellationToken.None);

        Assert.Equal("POL-EXISTENTE", Assert.IsType<Issued>(outcome).PolicyNumber);
        Assert.Equal(1, legacy.FindCalls);
        Assert.Equal(0, legacy.IssueCalls);
    }

    [Fact]
    public async Task RC05_UnReintentoTrasUnaRespuestaPerdidaNoReemite()
    {
        var legacy = new FakeLegacyIssuer();
        // La primera vez el emisor emite, pero la respuesta no llega.
        legacy.OnIssue = (request, _) =>
        {
            legacy.Seed(request.ExternalRef, "POL-PERDIDA");
            return Task.FromResult<LegacyReply>(new LegacyReply.NoAnswer("sin respuesta del emisor legado"));
        };
        var service = Service(legacy);

        var first = await service.IssueAsync(Samples.Request(), CancellationToken.None);
        var second = await service.IssueAsync(Samples.Request(), CancellationToken.None);

        Assert.IsType<UnknownResult>(first);
        Assert.Equal("POL-PERDIDA", Assert.IsType<Issued>(second).PolicyNumber);
        Assert.Equal(1, legacy.IssueCalls);
    }

    [Fact]
    public async Task ErrorDeNegocio_CuandoElEmisorRechaza()
    {
        var legacy = new FakeLegacyIssuer
        {
            OnIssue = (_, _) => Task.FromResult<LegacyReply>(
                new LegacyReply.Rejected("ISSUER_BUSINESS_ERROR", "el emisor legado rechazó la solicitud")),
        };

        var outcome = await Service(legacy).IssueAsync(Samples.Request(), CancellationToken.None);

        var error = Assert.IsType<BusinessError>(outcome);
        Assert.Equal("ISSUER_BUSINESS_ERROR", error.Code);
        Assert.Equal("el emisor legado rechazó la solicitud", error.Message);
    }

    [Fact]
    public async Task ErrorTecnico_CuandoElEmisorDeclaraUnaFalla()
    {
        var legacy = new FakeLegacyIssuer
        {
            OnIssue = (_, _) => Task.FromResult<LegacyReply>(new LegacyReply.TechnicalFailure("falla técnica")),
        };

        var outcome = await Service(legacy).IssueAsync(Samples.Request(), CancellationToken.None);

        Assert.Equal("falla técnica", Assert.IsType<TechnicalError>(outcome).Cause);
    }

    [Fact]
    public async Task ResultadoDesconocido_CuandoNoHayRespuestaDelEmisor()
    {
        var legacy = new FakeLegacyIssuer
        {
            OnIssue = (_, _) => Task.FromResult<LegacyReply>(new LegacyReply.NoAnswer("sin respuesta")),
        };

        var outcome = await Service(legacy).IssueAsync(Samples.Request(), CancellationToken.None);

        Assert.Equal(Samples.ExternalRef, Assert.IsType<UnknownResult>(outcome).ExternalRef);
    }

    [Fact]
    public async Task ResultadoDesconocido_SiLaConsultaNoRespondeNoSeEmite()
    {
        var legacy = new FakeLegacyIssuer
        {
            OnFind = (_, _) => Task.FromResult<LegacyReply>(new LegacyReply.NoAnswer("sin respuesta")),
        };

        var outcome = await Service(legacy).IssueAsync(Samples.Request(), CancellationToken.None);

        Assert.IsType<UnknownResult>(outcome);
        Assert.Equal(0, legacy.IssueCalls);
    }

    [Fact]
    public async Task ErrorTecnico_SiLaConsultaFallaNoSeEmite()
    {
        var legacy = new FakeLegacyIssuer
        {
            OnFind = (_, _) => Task.FromResult<LegacyReply>(new LegacyReply.TechnicalFailure("consulta caída")),
        };

        var outcome = await Service(legacy).IssueAsync(Samples.Request(), CancellationToken.None);

        Assert.IsType<TechnicalError>(outcome);
        Assert.Equal(0, legacy.IssueCalls);
    }

    [Fact]
    public async Task UnTimeoutEsResultadoDesconocidoYNoUnFallo()
    {
        var legacy = new FakeLegacyIssuer
        {
            OnIssue = async (_, token) =>
            {
                await Task.Delay(Timeout.Infinite, token);
                return new LegacyReply.NoAnswer("nunca llega");
            },
        };

        var outcome = await Service(legacy, TimeSpan.FromMilliseconds(50))
            .IssueAsync(Samples.Request(), CancellationToken.None);

        Assert.IsType<UnknownResult>(outcome);
    }

    [Fact]
    public async Task UnTimeoutEnLaConsultaTambienEsResultadoDesconocido()
    {
        var legacy = new FakeLegacyIssuer
        {
            OnFind = async (_, token) =>
            {
                await Task.Delay(Timeout.Infinite, token);
                return new LegacyReply.NotFound();
            },
        };

        var outcome = await Service(legacy, TimeSpan.FromMilliseconds(50))
            .IssueAsync(Samples.Request(), CancellationToken.None);

        Assert.IsType<UnknownResult>(outcome);
        Assert.Equal(0, legacy.IssueCalls);
    }

    [Fact]
    public async Task SiQuienLlamaCancelaLaCancelacionSePropaga()
    {
        using var cts = new CancellationTokenSource();
        var legacy = new FakeLegacyIssuer
        {
            OnIssue = async (_, token) =>
            {
                await cts.CancelAsync();
                await Task.Delay(Timeout.Infinite, token);
                return new LegacyReply.NoAnswer("nunca llega");
            },
        };

        await Assert.ThrowsAnyAsync<OperationCanceledException>(
            () => Service(legacy).IssueAsync(Samples.Request(), cts.Token));
    }

    [Fact]
    public async Task SolicitudInvalida_NoLlegaAlEmisor()
    {
        var legacy = new FakeLegacyIssuer();

        var outcome = await Service(legacy)
            .IssueAsync(Samples.Request(vehicleType: "BOAT"), CancellationToken.None);

        var error = Assert.IsType<BusinessError>(outcome);
        Assert.Equal("SolicitudInválida", error.Code);
        Assert.Equal(0, legacy.FindCalls);
        Assert.Equal(0, legacy.IssueCalls);
    }

    [Fact]
    public async Task RC10_UnTextoDelEmisorNoDevuelveLaPlacaNiElDocumentoEnClaro()
    {
        var legacy = new FakeLegacyIssuer
        {
            OnIssue = (_, _) => Task.FromResult<LegacyReply>(new LegacyReply.Rejected(
                "ISSUER_BUSINESS_ERROR",
                $"placa {Samples.Plate} duplicada para el documento {Samples.Document}")),
        };

        var outcome = await Service(legacy).IssueAsync(Samples.Request(), CancellationToken.None);

        var error = Assert.IsType<BusinessError>(outcome);
        Assert.DoesNotContain(Samples.Plate, error.Message);
        Assert.DoesNotContain(Samples.Document, error.Message);
    }

    [Fact]
    public async Task RC10_UnaCausaTecnicaNoDevuelveElDatoEnClaro()
    {
        var legacy = new FakeLegacyIssuer
        {
            OnIssue = (_, _) => Task.FromResult<LegacyReply>(
                new LegacyReply.TechnicalFailure($"fallo con {Samples.Plate}")),
        };

        var outcome = await Service(legacy).IssueAsync(Samples.Request(), CancellationToken.None);

        Assert.DoesNotContain(Samples.Plate, Assert.IsType<TechnicalError>(outcome).Cause);
    }
}
