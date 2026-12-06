using Emission.Application;
using Emission.Domain;

namespace Emission.Tests;

/// <summary>Emisor legado en memoria: guarda las pólizas por referencia, como el simulador.</summary>
internal sealed class FakeLegacyIssuer : ILegacyIssuer
{
    private readonly Dictionary<string, string> _policies = new();

    public int FindCalls { get; private set; }

    public int IssueCalls { get; private set; }

    /// <summary>Si se define, reemplaza la respuesta de la consulta.</summary>
    public Func<IssuanceRequest, CancellationToken, Task<LegacyReply>>? OnFind { get; set; }

    /// <summary>Si se define, reemplaza la respuesta de la emisión.</summary>
    public Func<IssuanceRequest, CancellationToken, Task<LegacyReply>>? OnIssue { get; set; }

    public void Seed(string externalRef, string policyNumber) => _policies[externalRef] = policyNumber;

    public Task<LegacyReply> FindAsync(IssuanceRequest request, CancellationToken cancellationToken)
    {
        FindCalls++;
        if (OnFind is not null)
        {
            return OnFind(request, cancellationToken);
        }

        LegacyReply reply = _policies.TryGetValue(request.ExternalRef, out var number)
            ? new LegacyReply.Policy(number)
            : new LegacyReply.NotFound();
        return Task.FromResult(reply);
    }

    public Task<LegacyReply> IssueAsync(IssuanceRequest request, CancellationToken cancellationToken)
    {
        IssueCalls++;
        if (OnIssue is not null)
        {
            return OnIssue(request, cancellationToken);
        }

        var number = "POL-" + request.ExternalRef[..4].ToUpperInvariant();
        _policies[request.ExternalRef] = number;
        return Task.FromResult<LegacyReply>(new LegacyReply.Policy(number));
    }
}
