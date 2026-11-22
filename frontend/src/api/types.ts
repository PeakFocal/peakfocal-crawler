// SPDX-License-Identifier: Apache-2.0
// Types of the generated bindings (frontend/bindings, written by
// wails3 generate bindings from internal/desktop), re-exported under
// short names so components do not import generated paths.

export type * as config from "../../bindings/github.com/cnu/sitewise/internal/config/models";
export {
  Mode,
  RenderMode,
  RobotsMode,
  Scope,
  Viewport,
} from "../../bindings/github.com/cnu/sitewise/internal/config/models";
export type {
  ActiveProfile,
  AppInfo,
  CrawlStats,
  DataChanged,
  ExportFormatInfo,
  ExportInput,
  GridCond,
  GridRequest,
  GridRow,
  GridWindow,
  JobProgress,
  PageDetails,
  Recent,
  Section,
  SectionCount,
  SourceView,
  StateChange,
  TypeFilter,
  URLFinding,
} from "../../bindings/github.com/cnu/sitewise/internal/desktop/models";
export type { Column, Field, Sort, Window } from "../../bindings/github.com/cnu/sitewise/internal/query/models";
export type {
  BrowserInfo,
  CrawlID,
  Link,
  RecordField,
  RedirectHop,
  Status,
} from "../../bindings/github.com/cnu/sitewise/internal/service/models";
export {
  ExportFormat,
  LinkDirection,
  Representation,
  State,
} from "../../bindings/github.com/cnu/sitewise/internal/service/models";
