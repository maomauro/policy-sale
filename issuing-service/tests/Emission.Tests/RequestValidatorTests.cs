using Emission.Domain;

namespace Emission.Tests;

public class RequestValidatorTests
{
    private const int Year = 2026;

    [Fact]
    public void UnaSolicitudCompletaEsValida()
    {
        Assert.Null(RequestValidator.Validate(Samples.Request(), Year));
    }

    [Fact]
    public void ElAnioDelVehiculoPuedeSerElSiguiente()
    {
        Assert.Null(RequestValidator.Validate(Samples.Request(year: Year + 1), Year));
        Assert.NotNull(RequestValidator.Validate(Samples.Request(year: Year + 2), Year));
        Assert.NotNull(RequestValidator.Validate(Samples.Request(year: 1949), Year));
    }

    [Fact]
    public void ElTipoDeVehiculoDebeSerConocido()
    {
        Assert.NotNull(RequestValidator.Validate(Samples.Request(vehicleType: "BOAT"), Year));
    }

    [Theory]
    [InlineData("")]
    [InlineData("12.5.0")]
    [InlineData("-5.00")]
    [InlineData("0.00")]
    [InlineData("1,200,000")]
    [InlineData("1.234")]
    public void LaPrimaDebeSerUnDecimalPositivo(string premium)
    {
        var request = Samples.Request() with { Premium = premium };
        Assert.NotNull(RequestValidator.Validate(request, Year));
    }

    [Theory]
    [InlineData("cop")]
    [InlineData("CO")]
    [InlineData("")]
    public void LaMonedaSonTresLetrasMayusculas(string currency)
    {
        var request = Samples.Request() with { Currency = currency };
        Assert.NotNull(RequestValidator.Validate(request, Year));
    }

    [Fact]
    public void LaReferenciaEsObligatoria()
    {
        Assert.NotNull(RequestValidator.Validate(Samples.Request(externalRef: " "), Year));
    }

    [Fact]
    public void LaPlacaSoloAdmiteLetrasYDigitos()
    {
        var request = Samples.Request() with { Plate = new SensitiveText("AB*123", visibleTail: 3) };
        Assert.NotNull(RequestValidator.Validate(request, Year));
    }

    [Fact]
    public void RC10_ElMensajeDeErrorNoRepiteLosDatos()
    {
        var request = Samples.Request() with { Document = new SensitiveText("12", visibleTail: 0) };
        var problem = RequestValidator.Validate(request, Year);

        Assert.NotNull(problem);
        Assert.DoesNotContain(Samples.Plate, problem);
        Assert.DoesNotContain("12", problem);
    }
}
