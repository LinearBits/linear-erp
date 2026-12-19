# LinearBits ERP credits and notices

Copyright © 2026 Ahmed Abdelmaaboud and the respective rights holders. Linear Bits LLC operates LinearBits. The [license map](LICENSE-MAP.md) identifies the first-party application code covered by the [Business Source License 1.1](LICENSE). Separate licenses, third-party rights and earlier grants remain in effect. See the [trademark policy](TRADEMARKS.md) for names and logos.

## Separately licensed ERP packages

The following packages retain [AGPL-3.0-or-later](LICENSE-AGPL). Their notices include the applicable section 7 terms. Keep the package license and notice together when redistributing each package.

| Package | License | Notice |
| --- | --- | --- |
| `@linearbits/industry-packs` | [License](addons/industry-packs/LICENSE) | [Notice](addons/industry-packs/NOTICE) |
| `@linearbits/label-templates` | [License](addons/label-templates/LICENSE) | [Notice](addons/label-templates/NOTICE) |
| `@linearbits/locale-egypt` | [License](addons/locale-egypt/LICENSE) | [Notice](addons/locale-egypt/NOTICE) |
| `linearml-erp` | [License](ml/services/erp/LICENSE) | [Notice](ml/services/erp/NOTICE) |

## Supabase Studio

Copyright 2024 Supabase. The [upstream project](https://github.com/supabase/supabase/tree/524614094a4e5973d9b669869ab7b4d1ed85ead1/apps/studio) uses the [Apache License 2.0](https://github.com/supabase/supabase/blob/524614094a4e5973d9b669869ab7b4d1ed85ead1/LICENSE). A [copy of the license](LICENSE-APACHE) accompanies this repository.

LinearBits adapted the following controls for ERP. The files identify the ports, some of which came through an earlier ERP implementation. The linked upstream revision documents the license. The exact revision used for each port is unspecified. The Apache license continues to cover upstream material in these adaptations.

- [CopyButton](web/apps/erp/components/CopyButton.tsx), [DetailRow](web/apps/erp/components/DetailRow.tsx), [DownloadResultsButton](web/apps/erp/components/DownloadResultsButton.tsx) and [JsonFormatter](web/apps/erp/components/JsonFormatter.tsx)
- [LoadingOpacity](web/apps/erp/components/LoadingOpacity.tsx), [LogsBarChart](web/apps/erp/components/LogsBarChart.tsx), [OperatorSymbolBadge](web/apps/erp/components/OperatorSymbolBadge.tsx) and [PasswordStrengthBar](web/apps/erp/components/PasswordStrengthBar.tsx)
- [ReferenceRecordPeek](web/apps/erp/components/ReferenceRecordPeek.tsx), [StatusCode](web/apps/erp/components/StatusCode.tsx), [TimestampInfo](web/apps/erp/components/TimestampInfo.tsx), [useCellCopyShortcut](web/apps/erp/hooks/useCellCopyShortcut.ts) and [useCommandMenuHistory](web/apps/erp/hooks/useCommandMenuHistory.ts)

LinearBits additionally adapted 50 components and patterns from a local `supabase/supabase` snapshot (`apps/studio`, `apps/ui-library`, `packages/ui`, and `packages/ui-patterns`, Apache License 2.0) under [web/apps/erp/components/studio/](web/apps/erp/components/studio/). Each file names its exact upstream source path; the Apache license continues to cover upstream material in these adaptations:

- Data & lists (`data/`): `LiveButton`, `FilterPopover`, `SortDropdown`, `CollapsibleDetailSection`, `TableRowNoResults`, `ResourceList`, `SelectionListState` and `RowCarousel`
- Charts & telemetry (`charts/`): `ChartHeader`, `SparkBar`, `SingleStat`, `TimelineChart`, `NoDataPlaceholder`, `ChartHighlightActions` and `ThresholdZoneLine`
- Forms & pickers (`forms/`): `MultiSelect`, `ExpandingTextArea`, `TwoOptionToggle`, `DateRangePicker`, `FormSectionCollapse`, `FormBoxEmpty` and `Dropzone`
- Workflow & timers (`workflow/`): `SteppedFlow`, `CountdownTimerRadial`, `CountdownTimerSpan`, `CountdownWidget`, `SuccessCheck` and `SortableSection`
- Feedback & banners (`feedback/`): `BannerStack`, `AlertError`, `InformationBox`, `NoPermission`, `NoSearchResults`, `ErrorCodeTooltip` and `FeatureBanner`
- Navigation & disclosure (`navigation/`): `TreeView`, `NavMenu`, `SkipToContent`, `CollapsibleCardSection` and `DialogDisclosure`
- Display & micro-interactions (`display/`): `AnimatedCounter`, `CrossfadeIcon`, `ActionCard`, `CardButton`, `StatusIcon` and `AvatarStack`
- Observability, diff, access & billing (`ops/`): `TraceWaterfall`, `AuditDiffViewer`, `RoleImpersonationPopover` and `ChargeBreakdown`

## Fonts embedded in the PDF renderer

Copyright 2022 The Noto Project Authors. The [font package](backend/assets/fonts/fonts.go) embeds regular and bold fonts with their SIL Open Font License 1.1 notices.

| Family | Project | Bundled license |
| --- | --- | --- |
| Noto Sans 2.015 | [Noto Latin, Greek and Cyrillic](https://github.com/notofonts/latin-greek-cyrillic) | [OFL-NotoSans.txt](backend/assets/fonts/OFL-NotoSans.txt) |
| Noto Naskh Arabic 2.021 | [Noto Arabic](https://github.com/notofonts/arabic) | [OFL-NotoNaskhArabic.txt](backend/assets/fonts/OFL-NotoNaskhArabic.txt) |

## Dependencies installed during a build

- The [labeling runtime](ml/tooling/labeling/pyproject.toml) installs HumanSignal’s `label-studio-ml` at [revision 0dfa4923](https://github.com/HumanSignal/label-studio-ml-backend/tree/0dfa4923c2a05d4ce00b2e8c18b37e935b35bb73). Copyright 2019 Heartex, Inc. Its [Apache License 2.0](https://github.com/HumanSignal/label-studio-ml-backend/blob/0dfa4923c2a05d4ce00b2e8c18b37e935b35bb73/LICENSE) is separate from the license of the [ERP labeling integration](ml/services/erp/src/linearml_erp/labeling/).
- The [Go module](backend/go.mod) uses a locally prepared copy of GoRules ZEN Go. Copyright 2024 GoRules.io. Retain the [MIT license for v0.20.0](https://github.com/gorules/zen-go/blob/v0.20.0/LICENSE) with copies of that binding.

For other dependencies, consult the [Go module checksums](backend/go.sum), [ML lockfile](ml/uv.lock), [labeling lockfile](ml/tooling/labeling/uv.lock) and the host web build’s dependency records. Binary distributions and container images can include additional libraries. Check the resolved versions and include the license texts and notices for the components actually distributed.
