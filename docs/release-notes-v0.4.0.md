# Stresswire v0.4.0 Developer Preview

Try an isolated bank outage without starting a separate application. From the directory containing the verified v0.4.0 executable, run the following commands individually. In PowerShell use `.\stresswire.exe`.

```sh
./stresswire demo
./stresswire demo --case missing-context
./stresswire demo --console
```

- **First experiment.** Watch a live balance of 42 become a cached 40 during an attributed HTTP 503, then return to 42. A verified pass exits 0. The second command intentionally exits 3 because the app omitted the test context during the fault.
- **Explore the evidence.** The third command starts a fresh authenticated console session on loopback. Open the printed URL manually, sign in with the one-time code and inspect Run history. Download JSON and JUnit before stopping with Ctrl+C or reaching the ten-minute limit. For one-shot file exports use `demo --json outage.json --junit outage.xml` with fresh paths.
- **Connect an application.** Follow the [integration guide](integration-recipes.md) for Go, Node.js/TypeScript and Python. The [CI guide](ci-resilience.md) explains how to preserve the original status and require a verified case. Existing example suites retain their original intent.
- **Distribution.** The five native packages include executable identity, SPDX inventories and licence notices. The release checks validate package contents against the source, Go build metadata and the requested version.

## Upgrading from an earlier preview

Stop the old process cleanly and back up the private database and any remaining sidecars together. Preserve configuration, target files and credentials separately. Check the new executable's version before opening a disposable copy. Validate your existing inputs and check saved definitions, retained results and a new test before switching your working installation. Older records keep their recorded meaning. An omitted or legacy intent cannot establish a new verified outcome.

For rollback, stop the new process and use the earlier executable with an untouched backup. Opening a database written by a newer binary with an earlier one has no downgrade guarantee. See [persistence and recovery](persistence.md).

## Boundaries

This Developer Preview is for trusted development environments. The self-contained cases use synthetic data and numeric loopback listeners. Package downloads, browser background activity and operator changes to destinations are outside the offline experiment. Use private temporary storage, including a restricted Windows ACL. A hard kill can leave state behind. The management session is privileged. No production, beta, physical-device or usability certification is implied.
