using Emission.Domain;

namespace Emission.Tests;

/// <summary>Datos de prueba. La placa y el documento son inventados.</summary>
internal static class Samples
{
    public const string Plate = "ABC123";
    public const string Document = "1234567890";
    public const string ExternalRef = "0b6f4f0e-1b6a-4c63-a0f3-0c4a8d1b7a10";

    public static IssuanceRequest Request(string? externalRef = null, string? vehicleType = null, int? year = null) =>
        new(
            externalRef ?? ExternalRef,
            new SensitiveText(Plate, visibleTail: 3),
            new SensitiveText(Document),
            year ?? 2020,
            vehicleType ?? "CAR",
            "11001",
            "1200000.00",
            "COP",
            "corr-1");
}
