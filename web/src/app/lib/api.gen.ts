// Tipos del JSON que manda el hub, generados desde Go por
// internal/hub/tsgen_test.go: no se edita a mano. Para regenerarlo:
//   go test ./internal/hub -run TestTSGen -update

export interface AgentCheckResult {
  diff: string;
  warnings?: string[] | null;
}

export interface AgentErrorBody {
  error: string;
  output?: string;
}

export interface AgentHostInfo {
  hostname: string;
  kernel: string;
  cpu_model: string;
  threads: number;
  uptime_s: number;
}

export interface AgentStackFile {
  name: string;
  path: string;
  exists: boolean;
  content: string;
  hash: string;
}

export interface AgentWriteResult {
  hash: string;
  diff: string;
  commit?: string;
  notice?: string;
}

export interface ApiCard {
  key: string;
  name: string;
  description: string;
  icon: string;
  logo: ApiLogo | null;
  iconSet: string;
  iconLocked: boolean;
  url: string;
  href: string;
  state: State;
  stateLabel: string;
  reason: string;
  group: string;
  members: ApiMember[] | null;
  stackHref: string;
  metricsHref: string;
  nameLocked: boolean;
  groupLocked: boolean;
  separated: boolean;
  separateLocked: boolean;
  editHref: string;
  found: boolean;
  hiddenLocked: boolean;
  alert: boolean;
  alertLocked: boolean;
  upHref?: string;
  host: string;
  cpu: number | null;
  mem: number | null;
  hours: number[];
}

export interface ApiGroup {
  name: string;
  otros: boolean;
  locked: boolean;
  empty: boolean;
  orderLocked: boolean;
  cards: ApiCard[] | null;
}

export interface ApiHostProblem {
  name: string;
  err: string;
  lastOK: string;
}

export interface ApiLogo {
  src: string;
  srcDark?: string;
  mono?: boolean;
}

export interface ApiMember {
  key: string;
  name: string;
  href: string;
  nameLocked: boolean;
  separateLocked: boolean;
  hiddenLocked: boolean;
  alert: boolean;
  alertLocked: boolean;
  state: State;
  stateLabel: string;
  reason: string;
}

export interface ApiNotification {
  id: string;
  level: State;
  icon: string;
  title: string;
  detail: string;
  href: string;
  at: string;
  unread: boolean;
}

export interface ApiNotifications {
  now: number;
  unread: number;
  level: State;
  active: ApiNotification[] | null;
  items: ApiNotification[] | null;
}

export interface ApiPortada {
  live: boolean;
  demo: boolean;
  groups: ApiGroup[] | null;
  summary: ApiSummary;
  hiddenCount: number;
  foundPending: number;
  foundFailing: number;
  hostProblems: ApiHostProblem[] | null;
  updated: string;
}

export interface ApiSummary {
  up: number;
  degraded: number;
  down: number;
  unknown: number;
  stopped: number;
}

export interface Bar {
  Class: string;
  From: GoTime;
  To: GoTime;
  Summary: string;
}

export interface ChartLine {
  key: string;
  label: string;
}

export interface ChartSpec {
  Title: string;
  Unit: string;
  Stack: boolean;
  Series: string;
  ID: string;
  Hidden: boolean;
}

export interface CheckPanel {
  Kind: string;
  Target: string;
  State: State;
  Last: string;
  LastAt: GoTime;
  Latency: string;
  Uptime: string;
  Cert: string;
  CertWarn: boolean;
  Bars: Bar[] | null;
}

export interface ContainerRow {
  Name: string;
  Image: string;
  State: string;
  Health: string;
  Restarts: number;
}

export interface ContainerUse {
  Name: string;
  Href: string;
  CPU: string;
  Mem: string;
  NetRx: string;
  NetTx: string;
}

export interface EventRow {
  At: GoTime;
  State: State;
  Reason: string;
}

export interface ExternalForm {
  ID: string;
  Name: string;
  Group: string;
  URL: string;
  Description: string;
  Kind: string;
  Target: string;
  Expect: string;
  Redirects: boolean;
  Interval: string;
  Timeout: string;
  Errors: string[] | null;
  Groups: string[] | null;
}

export interface FoundHost {
  Host: string;
  Rows: FoundRow[] | null;
  Failing: number;
}

export interface FoundRow {
  Host: string;
  Kind: string;
  Name: string;
  Label: string;
  State: State;
  Reason: string;
  Detail: string;
  InFile: string;
  Key: string;
  Href: string;
  Icon: string;
  Logo: IconsRef | null;
  IconSet: string;
  Sub: string;
  Shown: boolean;
}

export interface FsRow {
  Mount: string;
  Device: string;
  FSType: string;
  Used: string;
  Total: string;
  Pct: number;
  PctText: string;
  Warn: boolean;
}

// Hora en RFC 3339. La hora cero de Go (0001-01-01T00:00:00Z) quiere decir "sin hora".
export type GoTime = string;

export interface Group {
  Name: string;
  Services: ServiceCard[] | null;
  Otros: boolean;
  Locked: boolean;
  Empty: boolean;
  OrderLocked: boolean;
}

export interface GuestRow {
  Kind: string;
  Name: string;
  Status: string;
  Icon: string;
  Logo: IconsRef | null;
  Key: string;
  IconSet: string;
  VMID: number;
  Href: string;
  State: State;
  CPU: string;
  Mem: string;
  MemPct: number;
}

export interface HiddenRow {
  Key: string;
  Name: string;
  Detail: string;
  At: GoTime;
  Locked: boolean;
}

export interface HostHardware {
  Name: string;
  OK: boolean;
  NoSystem: boolean;
  Waiting: boolean;
  Info: AgentHostInfo;
  Uptime: string;
  At: GoTime;
  Errors: string[] | null;
  Tiles: HwCard[] | null;
  Charts: ChartSpec[] | null;
  FS: FsRow[] | null;
  FSChart: ChartSpec | null;
  SMART: SmartRow[] | null;
  Guests: GuestRow[] | null;
  GuestCharts: ChartSpec[] | null;
  Containers: StackUse[] | null;
  MoreCount: number;
  Storage: HwCard[] | null;
  GuestCards: HwCard[] | null;
  Sections: HwSection[] | null;
}

export interface HostStatus {
  Name: string;
  OK: boolean;
  Err: string;
  LastOK: GoTime;
}

export interface HwCard {
  ID: string;
  Hidden: boolean;
  Icon: string;
  Logo: IconsRef | null;
  Title: string;
  Aside: string;
  Value: string;
  Unit: string;
  HasBar: boolean;
  Pct: number;
  Warn: boolean;
  Sub: string;
  State: State;
  StateLabel: string;
  StateTitle: string;
  Href: string;
  Key: string;
  IconSet: string;
}

export interface HwSection {
  ID: string;
  Title: string;
  Hidden: boolean;
}

export interface IconHit {
  spec: string;
  title: string;
  src: string;
  srcDark?: string;
}

export interface IconsRef {
  Src: string;
  SrcDark: string;
  Mono: boolean;
}

export interface LogEvent {
  ts: GoTime;
  stream: string;
  line: string;
  c?: string;
  lvl?: string;
}

export interface MemberChip {
  Name: string;
  Href: string;
  State: State;
}

export interface MemberRow {
  Href: string;
  Name: string;
  Key: string;
  NameLocked: boolean;
  SeparateLocked: boolean;
  HiddenLocked: boolean;
  Alert: boolean;
  AlertLocked: boolean;
  State: State;
  Reason: string;
}

export interface MetricSeries {
  key: string;
  avg: (number | null)[];
  max: (number | null)[];
}

export interface MetricsData {
  range: string;
  res: number;
  t: number[];
  series: MetricSeries[];
}

export interface Muestra {
  Cards: ApiCard[] | null;
  Tiles: HwCard[] | null;
  States: State[] | null;
  Rows: HiddenRow[] | null;
  Notifs: ApiNotifications;
  Service: ServiceDetail;
  Stack: ServiceDetail;
}

export interface PageData {
  Title: string;
  Demo: boolean;
  Live: boolean;
  Svc: ServiceDetail | null;
  Ext: ExternalForm | null;
  Stack: StackPage | null;
  Groups: Group[] | null;
  Summary: Summary;
  HiddenCount: number;
  FoundPending: number;
  Found: FoundHost[] | null;
  FoundFailing: number;
  Hardware: HostHardware[] | null;
  HWHost: string;
  Charts: ChartSpec[] | null;
  Tab: string;
  Export: string;
  Hidden: HiddenRow[] | null;
  HostProblems: HostStatus[] | null;
  Updated: GoTime;
  Muestra: Muestra | null;
  Error: string;
  Username: string;
  Setup: boolean;
}

export interface RunEnd {
  text: string;
  ok: boolean;
}

export interface RunLine {
  ts: GoTime;
  stream: string;
  line: string;
}

export interface RunStarted {
  run: string;
}

export interface ServiceCard {
  UpHref: string;
  Href: string;
  Name: string;
  Description: string;
  Icon: string;
  Logo: IconsRef | null;
  IconSet: string;
  IconLocked: boolean;
  URL: string;
  State: State;
  Reason: string;
  Group: string;
  Key: string;
  Members: MemberRow[] | null;
  StackHref: string;
  MetricsHref: string;
  NameLocked: boolean;
  GroupLocked: boolean;
  Separated: boolean;
  SeparateLocked: boolean;
  EditHref: string;
  Found: boolean;
  HiddenLocked: boolean;
  Alert: boolean;
  AlertLocked: boolean;
  Host: string;
  CPU: number | null;
  Mem: number | null;
  Hours: number[] | null;
}

export interface ServiceDetail {
  ID: string;
  Name: string;
  Description: string;
  Icon: string;
  Logo: IconsRef | null;
  URL: string;
  State: State;
  Reasons: string[] | null;
  Source: string;
  Host: string;
  Containers: ContainerRow[] | null;
  StackURL: string;
  Members: MemberChip[] | null;
  LogsURL: string;
  NoLogs: string;
  ReportURL: string;
  PageURL: string;
  MetricsURL: string;
  Checks: CheckPanel[] | null;
  Events: EventRow[] | null;
}

export interface ServiceLink {
  Name: string;
  Href: string;
}

export interface SmartRow {
  TempC: number | null;
  Device: string;
  Model: string;
  Serial: string;
  State: State;
  Verdict: string;
  Temp: string;
  Hours: string;
  Sectors: string;
  Note: string;
}

export interface StackPage {
  Host: string;
  Project: string;
  Base: string;
  Dir: string;
  Compose: AgentStackFile;
  Env: AgentStackFile;
  Busy: boolean;
  Services: ServiceLink[] | null;
  Run: string;
  RunName: string;
  Err: string;
}

export interface StackUse {
  Name: string;
  Href: string;
  CPU: string;
  Mem: string;
  NetRx: string;
  NetTx: string;
  Logo: IconsRef | null;
  Icon: string;
  Members: ContainerUse[] | null;
}

export type State = string;

export interface StateEvent {
  ts: GoTime;
  state: string;
  label: string;
  reason?: string;
}

export interface Summary {
  Up: number;
  Degraded: number;
  Down: number;
  Unknown: number;
  Stopped: number;
}
