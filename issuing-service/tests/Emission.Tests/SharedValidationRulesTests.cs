using System.Text.Json;
using Emission.Domain;

namespace Emission.Tests;

/// <summary>
/// Reglas de validación compartidas con el orquestador (Go): los dos servicios leen los mismos casos de
/// <c>tests/contract/validation-cases.json</c>. Si una regla cambia, se cambia ese archivo y las dos
/// pruebas obligan a actualizar los dos servicios.
/// </summary>
public class SharedValidationRulesTests
{
    public sealed record Change(string? Plate, string? Document, int? VehicleYear, string? VehicleType, string? CityCode);

    public sealed record Case(string Name, Change Change, string Problem);

    public sealed record CasesFile(int CurrentYear, List<Case> Cases);

    private static readonly Lazy<CasesFile> Data = new(Load);

    public static IEnumerable<object[]> CaseNames() => Data.Value.Cases.Select(c => new object[] { c.Name });

    [Theory]
    [MemberData(nameof(CaseNames))]
    public void ElServicioDeEmisionAplicaLaMismaReglaQueElOrquestador(string name)
    {
        var testCase = Data.Value.Cases.Single(c => c.Name == name);
        var change = testCase.Change;

        // La solicitud base de Samples coincide con "base" del archivo compartido.
        var request = Samples.Request(vehicleType: change.VehicleType, year: change.VehicleYear) with
        {
            Plate = new SensitiveText(change.Plate ?? Samples.Plate, visibleTail: 3),
            Document = new SensitiveText(change.Document ?? Samples.Document),
            CityCode = change.CityCode ?? "11001",
        };

        Assert.Equal(testCase.Problem, RequestValidator.Validate(request, Data.Value.CurrentYear) ?? string.Empty);
    }

    private static CasesFile Load()
    {
        var dir = new DirectoryInfo(AppContext.BaseDirectory);
        while (dir is not null)
        {
            var path = Path.Combine(dir.FullName, "tests", "contract", "validation-cases.json");
            if (System.IO.File.Exists(path))
            {
                var options = new JsonSerializerOptions { PropertyNameCaseInsensitive = true };
                return JsonSerializer.Deserialize<CasesFile>(System.IO.File.ReadAllText(path), options)!;
            }

            dir = dir.Parent;
        }

        throw new FileNotFoundException(
            "No se encontró tests/contract/validation-cases.json al subir desde " + AppContext.BaseDirectory);
    }
}
