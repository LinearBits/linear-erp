# LinearBits ERP source release checklist

Keep private working history, internal tenant seeds, credentials, and release records in the private ops repository. This repository is source available under BUSL-1.1 with proprietary Canvas components; distributing or operating a combined commercial edition requires separate rights covering all affected components.

## Rights and contents

- [ ] Record the repository, commit, host revision, files, artifact hashes and intended audience. Confirm ownership, contributor permissions and third-party rights against the [license map](LICENSE-MAP.md) and [contributor agreement](CLA.md).
- [ ] Preserve [BSL 1.1](LICENSE), [AGPL v3](LICENSE-AGPL), [Canvas terms](LICENSE-CANVAS.md), [NOTICE](NOTICE), package notices and [brand terms](TRADEMARKS.md) as applicable. Record first public BSL distribution and track conversion at the earlier of the stated Change Date or the fourth anniversary.
- [ ] Check for prior grants and verify rights to the combined work. Keep all required corresponding source and network source offers. Exclude uncleared material and test the resulting build in a clean checkout.
- [ ] Review the workflow designer, interview boards, collaboration modules and layout editors against the [Canvas paths](LICENSE-MAP.md#canvas). Verify the runtime without any excluded modules.
- [ ] Use only synthetic tenants, employee and payroll records, tax examples and sample invoices. Check seed files, attachments, logs, model inputs and exports.
- [ ] Preserve the three data add-ons, shared contracts and ERP ML notices where shipped. Check the [Supabase, labeling, font and dependency terms](ATTRIBUTIONS.md), including Apache and OFL texts, against the built artifact. Run `make generated` and exercise a disposable tenant against the selected host.

## GitHub publication

- [ ] Prepare a reviewed snapshot with clean history. Inspect the archive, intended branches, tags, LFS objects, issue attachments, past releases and downloads. Scan for secrets and sensitive data, resolve findings and verify [private reporting](SECURITY.md) works.
- [ ] Test the [setup instructions](README.md) against the selected host and verify the packaged notices. Record the source digest and test results.
- [ ] Obtain explicit owner authorization for the exact revision, audience, visibility and artifacts before publication. A release tag or license change alone grants no such authorization.
