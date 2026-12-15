# LinearBits ERP license map

Linear Bits LLC operates LinearBits. See [NOTICE](NOTICE) for attribution and existing AGPL section 7 notices.

## Application code

[BUSL-1.1](LICENSE) covers this version of the first-party application software that Linear Bits LLC has authority to license. The application includes the Go API in `backend/`, the ERP client, administrator console and modules in `web/`, including premium features. The data add-ons, shared contracts in `packages/erp-shared/`, ERP ML service and build tools retain their separate terms.

Exclude [Canvas](#canvas), separately licensed files and packages, creative and educational content, data, brand assets, third-party material and contributions for which the licensor lacks the necessary rights. Apply those materials’ own terms, including any applicable terms for embedded or generated material. Where rights are unresolved, obtain clearance before distribution.

The additional production permission is limited to personal noncommercial study and the specified no-fee nonprofit classes. Other production uses require independent permission before conversion. For each version the change to [AGPL-3.0-only](LICENSE-AGPL) occurs on the earlier of December 15, 2030 and four years from first public distribution of that version under BSL. See [commercial licensing](COMMERCIAL-LICENSE.md) and [earlier grants](#earlier-grants).

## Canvas

The [Canvas license](LICENSE-CANVAS.md) applies to the first-party material in these paths. The license identifier is `LicenseRef-LinearBits-Canvas`. Paths are case sensitive and relative to the repository root. A trailing slash includes descendants and an asterisk matches within one path segment. File-specific licenses, third-party rights and prior grants remain in effect.

| License | Feature | Paths |
| --- | --- | --- |
| Canvas | Workflow designer, graph and sharing | `web/modules/automation/workflow/designer/`, `web/modules/automation/workflow/decision-graph/`, `web/modules/automation/workflow/pages/WorkflowDesignerPage*`, `web/modules/automation/workflow/pages/SharedWorkflowPage*`, `backend/internal/modules/workflow/*canvas*.go` |
| Canvas | Recruitment interview boards | `backend/internal/modules/recruitment/interviewcanvas/`, `web/modules/people/recruitment/pages/InterviewCanvasPage*` |
| Canvas | Collaborative workspaces | `backend/internal/modules/collaboration/`, `web/modules/workspace/collaboration/` |
| Canvas | Interactive layout editors | `web/modules/sales/price-tags/components/canvas/`, `web/modules/sales/price-tags/components/label/LabelCanvas*`, `web/modules/sales/price-tags/lib/canvasLimits*`, `web/modules/people/hr/orgChart/OrgCanvas*`, `web/modules/automation/dev-tools/cron/expression-canvas*`, `web/modules/automation/dev-tools/shared/PuzzleCanvas*` |

The workflow Go pattern covers direct children of `workflow/` only. It excludes the nested [HTTP adapter](backend/internal/modules/workflow/adapters/canvas/) and [platform route test](backend/internal/platform/app/routes_workflow_canvas_test.go). Both appeared in the initial AGPL release. A build that omits Canvas functionality must also account for these integration points.

The Canvas license grants no AGPL exception. For a combined edition, review [commercial licensing](COMMERCIAL-LICENSE.md) and obtain separate rights for every affected component. An AGPL-only build must exclude proprietary code unless independent rights allow its release under the AGPL.

## Other components

| Material | License |
| --- | --- |
| First-party ERP application, including workflow automation, edge functions, AI assistant, payroll, tax filing, anomaly detection and saved pivots, subject to the exceptions above | [BUSL-1.1](LICENSE) |
| [Shared contracts](packages/erp-shared/LICENSE), [ERP ML and forecasting service](ml/services/erp/LICENSE) and independent [build tools](scripts/) | [AGPL-3.0-or-later](LICENSE-AGPL) |
| [ERP labeling integration](ml/services/erp/src/linearml_erp/labeling/) | [AGPL-3.0-or-later](ml/services/erp/LICENSE) with the [ERP ML notice](ml/services/erp/NOTICE) |
| HumanSignal’s `label-studio-ml` dependency in the [labeling runtime](ml/tooling/labeling/pyproject.toml) | [Apache-2.0 at the pinned revision](https://github.com/HumanSignal/label-studio-ml-backend/blob/0dfa4923c2a05d4ce00b2e8c18b37e935b35bb73/LICENSE) |
| Industry packs, label templates and Egypt locale | AGPL-3.0-or-later under [each add-on’s license and notice](ATTRIBUTIONS.md#separately-licensed-erp-packages) |
| Separately licensed packages, content and artwork | Their own license notices |
| LinearBits and LinearBits ERP names, logos and icons | [Trademark policy](TRADEMARKS.md). All rights reserved. |
| Third-party source, assets and npm, Go or Python dependencies | Their respective [upstream terms](ATTRIBUTIONS.md) |

A file or component with its own license retains that grant. Earlier permissions remain in effect. Check the host platform and installed add-ons for their own licenses and notices. Private tenant seed data stays outside this repository.

The [Go module notice](backend/LICENSE) refers to files above `backend/`. For a standalone backend copy, preserve this map, the full [BSL](LICENSE), [AGPL](LICENSE-AGPL), [Canvas terms](LICENSE-CANVAS.md), [NOTICE](NOTICE), [attributions](ATTRIBUTIONS.md) and applicable component notices, including the bundled font licenses. Keep the directory layout so that the references resolve.

See [commercial licensing](COMMERCIAL-LICENSE.md) for separate agreements and the [Contributor Assignment Agreement](CLA.md) for contributions.

## Earlier grants

The [initial license map](https://github.com/LinearBits/linear-erp-oss/blob/cbf6536ad91041ec4e06b7688517e7519b04d9a1/LICENSE-MAP.md) included Canvas under AGPL-3.0-or-later. The [last pre-BSL map](https://github.com/LinearBits/linear-erp-oss/blob/e4787075667e28841a2dbce5c025555eb78310d0/LICENSE-MAP.md) records later exceptions. These references identify revisions in the original repository and may require access. Anyone who received material under an earlier grant keeps those rights subject to its conditions. Check the exact material, version and notice. A new label does not cancel earlier permissions or extend them to new code.

The [AGPL text](LICENSE-AGPL) serves two purposes. Existing AGPL-3.0-or-later components retain the option to use a later version and the applicable [section 7 notices](NOTICE). BSL conversion grants AGPL-3.0-only for the covered version. The earlier attribution terms do not attach by default to that conversion.
