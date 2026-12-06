namespace Emission.Domain;

/// <summary>
/// Texto que no puede aparecer completo en logs ni en errores (placa y documento, ADR-0007).
/// <see cref="ToString"/> devuelve siempre la máscara, así que imprimirlo por descuido es seguro.
/// El valor en claro solo sale con <see cref="Reveal"/>, que usa únicamente el cliente del emisor legado.
/// </summary>
public sealed class SensitiveText
{
    private const string Hidden = "***";
    private const int MinLengthToRedact = 3;

    private readonly string _value;
    private readonly int _visibleTail;

    /// <param name="value">Valor en claro.</param>
    /// <param name="visibleTail">Cuántos caracteres finales se dejan ver en la máscara (0 = ninguno).</param>
    public SensitiveText(string? value, int visibleTail = 0)
    {
        _value = value ?? string.Empty;
        _visibleTail = Math.Max(0, visibleTail);
    }

    public int Length => _value.Length;

    /// <summary>Devuelve el valor en claro. Solo para enviarlo al emisor legado.</summary>
    public string Reveal() => _value;

    /// <summary>Máscara segura para mostrar: asteriscos y, si se pidió, los últimos caracteres.</summary>
    public string Mask()
    {
        if (_value.Length == 0)
        {
            return string.Empty;
        }

        if (_visibleTail == 0)
        {
            return Hidden;
        }

        if (_value.Length <= _visibleTail)
        {
            return new string('*', _value.Length);
        }

        return new string('*', _value.Length - _visibleTail) + _value[^_visibleTail..];
    }

    /// <summary>Reemplaza por la máscara cualquier aparición del valor dentro de un texto externo.</summary>
    public string Redact(string text)
    {
        if (_value.Length < MinLengthToRedact || string.IsNullOrEmpty(text))
        {
            return text;
        }

        return text.Replace(_value, Mask(), StringComparison.OrdinalIgnoreCase);
    }

    public override string ToString() => Mask();
}
