# LinearBits ERP license map

Linear Bits LLC operates LinearBits. The [GNU Affero General Public License, version 3 or later](LICENSE) covers first-party ERP software, including Premium features, except for the designated Canvas paths below. See [NOTICE](NOTICE) for attribution and the applicable section 7 terms.

## Canvas

The [Canvas license](LICENSE-CANVAS.md) applies to the first-party material in these paths. The license identifier is `LicenseRef-LinearBits-Canvas`. Paths are case sensitive and relative to the repository root. A trailing slash includes descendants and an asterisk matches within one path segment. File-specific licenses, third-party rights and prior grants remain in effect.

| License | Feature | Paths |
| --- | --- | --- |
| Canvas | Workflow designer, graph and sharing | `web/modules/automation/workflow/designer/`, `web/modules/automation/workflow/decision-graph/`, `web/modules/automation/workflow/pages/WorkflowDesignerPage*`, `web/modules/automation/workflow/pages/SharedWorkflowPage*`, `backend/internal/modules/workflow/*canvas*.go` |
| Canvas | Recruitment interview boards | `backend/internal/modules/recruitment/interviewcanvas/`, `web/modules/people/recruitment/pages/InterviewCanvasPage*` |
| Canvas | Collaborative workspaces | `backend/internal/modules/collaboration/`, `web/modules/workspace/collaboration/` |
| Canvas | Interactive layout editors | `web/modules/sales/price-tags/components/canvas/`, `web/modules/sales/price-tags/components/label/LabelCanvas*`, `web/modules/sales/price-tags/lib/canvasLimits*`, `web/modules/people/hr/orgChart/OrgCanvas*`, `web/modules/automation/dev-tools/cron/expression-canvas*`, `web/modules/automation/dev-tools/shared/PuzzleCanvas*` |

The Canvas license grants no AGPL exception. For a combined edition, review [commercial licensing](COMMERCIAL-LICENSE.md) and obtain separate rights for every affected component. An AGPL-only build must exclude proprietary code unless independent rights allow its release under the AGPL.

## Other components

| Material | License |
| --- | --- |
| Go backend, web application, shared contracts and build tools | [AGPL-3.0-or-later](LICENSE) |
| Workflow automation, edge functions, AI assistant, ERP ML service, forecasting, payroll, tax filing, anomaly detection and saved pivots | [AGPL-3.0-or-later](LICENSE) |
| [ERP labeling integration](ml/services/erp/src/linearml_erp/labeling/) | [AGPL-3.0-or-later](ml/services/erp/LICENSE) with the [ERP ML notice](ml/services/erp/NOTICE) |
| HumanSignal’s `label-studio-ml` dependency in the [labeling runtime](ml/tooling/labeling/pyproject.toml) | [Apache-2.0 at the pinned revision](https://github.com/HumanSignal/label-studio-ml-backend/blob/0dfa4923c2a05d4ce00b2e8c18b37e935b35bb73/LICENSE) |
| Industry packs, label templates and Egypt locale | AGPL-3.0-or-later under each add-on’s license and notice |
| Separately licensed packages, content and artwork | Their own license notices |
| LinearBits and LinearBits ERP names, logos and icons | [Trademark policy](TRADEMARKS.md). All rights reserved. |
| Third-party source, assets and npm, Go or Python dependencies | Their respective upstream terms |

A file or component with its own license retains that grant. Earlier permissions remain in effect. Check the host platform and installed add-ons for their own licenses and notices. Private tenant seed data stays outside this repository.

See [commercial licensing](COMMERCIAL-LICENSE.md) for separate agreements and the [Contributor Assignment Agreement](CLA.md) for contributions.
