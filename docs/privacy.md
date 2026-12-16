# Privacy and local storage

fitr has no telemetry. With an installed artifact and a local backend,
measurement can run offline. Installed-model evaluation contacts the selected
endpoint. Check its location before supplying prompts or private prefix text.
A provider receives the input you send it, even if the resulting receipt
omits that text.

## When fitr uses the network

Installation, updates, approved pulls, explicit public source resolution
and requests to a selected remote endpoint can use the network. Source
resolution requests public metadata and can read bounded file prefixes.
An ordinary command never checks for updates in the background.

Ollama entries marked as remote are excluded from local measurement. Even
a loopback daemon can route a request elsewhere. Missing markers leave the
execution location uncertain. See [local execution](local-execution.md),
[backend setup](backends.md) and [optional external validation](external-validation.md).
Remote observations cannot establish local fit, placement, residency or speed.

## What stays on disk

Results stay local unless you choose to share them. Private discovery records
can include source URLs and their query strings. Use public permalinks or
labels. Keep [the results directory](usage.md#where-fitr-keeps-things)
private. An explicit JSON view can contain more detail than the terminal.

Source and artifact receipts use mode `0600` on Unix. On Windows they inherit
the destination directory's ACL. Choose a directory restricted to your
account. fitr neither encrypts receipts nor manages Windows ACLs.

## Before sharing

The self-contained HTML export omits raw model output, hostnames, local
paths, the raw fingerprint key and arbitrary runtime configuration. Review
the file before sharing. Private [workload bundles](workload-evidence.md)
retain hashes and a verifier receipt while omitting raw prompts, replies and
tool contents. These support integrity checks without providing full replay.

[Release checksums](usage.md#update) verify the downloaded bytes against
the published manifest. See [release signing](release-signing.md) for the
separate publisher verification design.
