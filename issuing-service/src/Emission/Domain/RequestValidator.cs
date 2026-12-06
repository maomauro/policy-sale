using System.Globalization;
using System.Text.RegularExpressions;

namespace Emission.Domain;

/// <summary>
/// Valida la solicitud con las mismas reglas con las que el orquestador la aceptó. Los mensajes
/// nunca repiten los valores recibidos: pueden ser datos personales.
/// </summary>
public static partial class RequestValidator
{
    public const int MinVehicleYear = 1950;

    private static readonly HashSet<string> VehicleTypes = new(StringComparer.Ordinal)
    {
        "CAR",
        "MOTORCYCLE",
        "TRUCK",
    };

    [GeneratedRegex("^[A-Z0-9]+$", RegexOptions.CultureInvariant)]
    private static partial Regex AlphanumericPattern();

    [GeneratedRegex("^[A-Z]{3}$", RegexOptions.CultureInvariant)]
    private static partial Regex CurrencyPattern();

    [GeneratedRegex(@"^[0-9]{1,12}(\.[0-9]{1,2})?$", RegexOptions.CultureInvariant)]
    private static partial Regex PremiumPattern();

    /// <summary>Devuelve el primer problema de la solicitud, o <c>null</c> si es válida.</summary>
    public static string? Validate(IssuanceRequest request, int currentYear)
    {
        var plate = request.Plate.Reveal();
        var document = request.Document.Reveal();

        if (string.IsNullOrWhiteSpace(request.ExternalRef) || request.ExternalRef.Length > 64)
        {
            return "externalRef es obligatoria y tiene hasta 64 caracteres";
        }

        if (plate.Length == 0 || plate.Length > 10 || !AlphanumericPattern().IsMatch(plate))
        {
            return "plate es obligatoria, de hasta 10 letras o dígitos";
        }

        if (document.Length < 4 || document.Length > 20)
        {
            return "document es obligatorio y tiene entre 4 y 20 caracteres";
        }

        if (request.VehicleYear < MinVehicleYear || request.VehicleYear > currentYear + 1)
        {
            return "vehicleYear está fuera de rango";
        }

        if (!VehicleTypes.Contains(request.VehicleType))
        {
            return "vehicleType debe ser CAR, MOTORCYCLE o TRUCK";
        }

        if (request.CityCode.Length == 0 || request.CityCode.Length > 10)
        {
            return "cityCode es obligatorio y tiene hasta 10 caracteres";
        }

        if (!PremiumPattern().IsMatch(request.Premium)
            || !decimal.TryParse(request.Premium, NumberStyles.AllowDecimalPoint, CultureInfo.InvariantCulture, out var premium)
            || premium <= 0)
        {
            return "premium debe ser un decimal positivo en texto, con hasta dos decimales";
        }

        if (!CurrencyPattern().IsMatch(request.Currency))
        {
            return "currency debe ser un código de tres letras mayúsculas";
        }

        return null;
    }
}
