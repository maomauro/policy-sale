namespace Emission.Domain;

/// <summary>Deja placa y documento en su forma canónica, igual que el orquestador.</summary>
public static class Normalizer
{
    /// <summary>Mayúsculas y sin espacios, guiones, puntos ni tabuladores.</summary>
    public static string Normalize(string? value)
    {
        if (string.IsNullOrWhiteSpace(value))
        {
            return string.Empty;
        }

        var upper = value.Trim().ToUpperInvariant();
        var chars = upper.Where(c => c is not (' ' or '-' or '.' or '\t'));
        return new string(chars.ToArray());
    }
}
