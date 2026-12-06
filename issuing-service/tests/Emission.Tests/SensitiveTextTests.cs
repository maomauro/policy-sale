using Emission.Domain;

namespace Emission.Tests;

public class SensitiveTextTests
{
    [Fact]
    public void RC10_LaPlacaSeMuestraConLosUltimosTresCaracteres()
    {
        Assert.Equal("***123", new SensitiveText("ABC123", visibleTail: 3).Mask());
    }

    [Fact]
    public void RC10_ElDocumentoNuncaSeMuestra()
    {
        var document = new SensitiveText("1234567890");
        Assert.Equal("***", document.Mask());
        Assert.DoesNotContain("1234", document.ToString());
    }

    [Fact]
    public void RC10_ImprimirLaSolicitudNoRevelaNiLaPlacaNiElDocumento()
    {
        var text = Samples.Request().ToString();

        Assert.DoesNotContain(Samples.Plate, text);
        Assert.DoesNotContain(Samples.Document, text);
        Assert.Contains("***123", text);
    }

    [Fact]
    public void RC10_UnTextoExternoQueTraeElDatoSeEnmascara()
    {
        var plate = new SensitiveText("ABC123", visibleTail: 3);
        var redacted = plate.Redact("el emisor rechazó la placa abc123 por duplicada");

        Assert.DoesNotContain("abc123", redacted, StringComparison.OrdinalIgnoreCase);
        Assert.Contains("***123", redacted);
    }

    [Fact]
    public void ElValorEnClaroSoloSaleConReveal()
    {
        Assert.Equal("ABC123", new SensitiveText("ABC123", visibleTail: 3).Reveal());
    }

    [Theory]
    [InlineData(" abc-123 ", "ABC123")]
    [InlineData("1.234.567-890", "1234567890")]
    [InlineData(null, "")]
    public void NormalizaComoElOrquestador(string? input, string expected)
    {
        Assert.Equal(expected, Normalizer.Normalize(input));
    }
}
