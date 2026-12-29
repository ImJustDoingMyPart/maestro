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

export interface AgentSettings {
  online: boolean;
  chosen: string;
  have: string[] | null;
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
  members: ApiMember[];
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
  canBeOff: boolean;
  onDemand: boolean;
  onDemandLocked: boolean;
  upHref?: string;
  host: string;
  cpu: number | null;
  mem: number | null;
  hours: number[];
  proposal: ProposalRow | null;
}

export interface ApiGroup {
  name: string;
  otros: boolean;
  locked: boolean;
  empty: boolean;
  orderLocked: boolean;
  cards: ApiCard[];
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
  onDemand: boolean;
  onDemandLocked: boolean;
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
  groups: ApiGroup[];
  summary: ApiSummary;
  hiddenCount: number;
  foundPending: number;
  foundFailing: number;
  hostProblems: ApiHostProblem[];
  updated: string;
}

export interface ApiSummary {
  up: number;
  degraded: number;
  down: number;
  unknown: number;
  stopped: number;
}

export interface AskBox {
  text: string;
  ref: string;
  helper: HelperView;
}

export interface Bar {
  class: string;
  from: GoTime;
  to: GoTime;
  summary: string;
}

export interface ChartLine {
  key: string;
  label: string;
}

export interface ChartSpec {
  title: string;
  unit: string;
  stack: boolean;
  series: string;
  id: string;
  hidden: boolean;
}

export interface CheckPanel {
  kind: string;
  target: string;
  state: State;
  last: string;
  lastAt: GoTime;
  latency: string;
  uptime: string;
  cert: string;
  certWarn: boolean;
  bars: Bar[] | null;
}

export interface ContainerRow {
  name: string;
  image: string;
  state: string;
  health: string;
  restarts: number;
}

export interface ContainerUse {
  name: string;
  href: string;
  cpu: string;
  mem: string;
  netRx: string;
  netTx: string;
}

export interface EventRow {
  at: GoTime;
  state: State;
  reason: string;
}

export interface ExternalForm {
  id: string;
  name: string;
  group: string;
  url: string;
  description: string;
  kind: string;
  target: string;
  expect: string;
  redirects: boolean;
  interval: string;
  timeout: string;
  errors: string[] | null;
  groups: string[] | null;
}

export interface FoundHost {
  host: string;
  rows: FoundRow[] | null;
  failing: number;
}

export interface FoundRow {
  host: string;
  kind: string;
  name: string;
  label: string;
  state: State;
  reason: string;
  detail: string;
  inFile: string;
  key: string;
  href: string;
  icon: string;
  logo: IconsRef | null;
  iconSet: string;
  sub: string;
  shown: boolean;
}

export interface FsRow {
  mount: string;
  device: string;
  fsType: string;
  used: string;
  total: string;
  pct: number;
  pctText: string;
  warn: boolean;
  virtual: boolean;
}

// Hora en RFC 3339. La hora cero de Go (0001-01-01T00:00:00Z) quiere decir "sin hora".
export type GoTime = string;

export interface Group {
  name: string;
  services: ServiceCard[] | null;
  otros: boolean;
  locked: boolean;
  empty: boolean;
  orderLocked: boolean;
}

export interface GuestRow {
  kind: string;
  name: string;
  status: string;
  icon: string;
  logo: IconsRef | null;
  key: string;
  iconSet: string;
  vmid: number;
  href: string;
  state: State;
  cpu: string;
  mem: string;
  memPct: number;
}

export interface HelperView {
  online: boolean;
  state: string;
  answer: string;
}

export interface HiddenRow {
  key: string;
  name: string;
  detail: string;
  at: GoTime;
  locked: boolean;
}

export interface HostHardware {
  name: string;
  ok: boolean;
  personal: boolean;
  agentDown: boolean;
  stale: boolean;
  noSystem: boolean;
  waiting: boolean;
  info: AgentHostInfo;
  guest: string;
  guestOf: string;
  uptime: string;
  at: GoTime;
  errors: string[] | null;
  tiles: HwCard[] | null;
  charts: ChartSpec[] | null;
  fs: FsRow[] | null;
  fsChart: ChartSpec | null;
  pools: PoolRow[] | null;
  smart: SmartRow[] | null;
  ram: string;
  guests: GuestRow[] | null;
  guestCharts: ChartSpec[] | null;
  containers: StackUse[] | null;
  moreCount: number;
  storage: HwCard[] | null;
  guestCards: HwCard[] | null;
  sections: HwSection[] | null;
}

export interface HostStatus {
  name: string;
  ok: boolean;
  err: string;
  lastOK: GoTime;
  personal: boolean;
  agentDown: boolean;
  stale: boolean;
}

export interface HwCard {
  id: string;
  hidden: boolean;
  icon: string;
  logo: IconsRef | null;
  title: string;
  aside: string;
  value: string;
  unit: string;
  hasBar: boolean;
  pct: number;
  warn: boolean;
  sub: string;
  state: State;
  stateLabel: string;
  stateTitle: string;
  href: string;
  key: string;
  iconSet: string;
}

export interface HwSection {
  id: string;
  title: string;
  hidden: boolean;
}

export interface IconHit {
  spec: string;
  title: string;
  src: string;
  srcDark?: string;
}

export interface IconsRef {
  src: string;
  srcDark: string;
  mono: boolean;
}

export interface LogEvent {
  ts: GoTime;
  stream: string;
  line: string;
  c?: string;
  lvl?: string;
}

export interface MemberChip {
  name: string;
  href: string;
  state: State;
}

export interface MemberRow {
  href: string;
  name: string;
  key: string;
  nameLocked: boolean;
  separateLocked: boolean;
  hiddenLocked: boolean;
  alert: boolean;
  alertLocked: boolean;
  onDemand: boolean;
  onDemandLocked: boolean;
  state: State;
  reason: string;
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

export interface NoticeEvent {
  ts: GoTime;
  text: string;
}

export interface PageData {
  title: string;
  demo: boolean;
  live: boolean;
  svc: ServiceDetail | null;
  ext: ExternalForm | null;
  stack: StackPage | null;
  groups: Group[] | null;
  summary: Summary;
  hiddenCount: number;
  foundPending: number;
  found: FoundHost[] | null;
  foundFailing: number;
  hardware: HostHardware[] | null;
  hwHost: string;
  charts: ChartSpec[] | null;
  tab: string;
  proposal: ProposalDetail | null;
  proposals: ProposalRow[] | null;
  mcp: boolean;
  agent?: AgentSettings | null;
  export: string;
  hidden: HiddenRow[] | null;
  hostProblems: HostStatus[] | null;
  updated: GoTime;
  error: string;
  username: string;
  setup: boolean;
}

export interface PoolRow {
  name: string;
  total: string;
  used: string;
  assigned: string;
  pct: number;
  pctText: string;
  warn: boolean;
}

export interface ProposalDetail {
  id: number;
  href: string;
  service: string;
  stack: string;
  host: string;
  project: string;
  kind: string;
  state: string;
  label: string;
  level: State;
  open: boolean;
  created: string;
  changed: string;
  detail: string;
  serviceHref: string;
  stackHref: string;
  reason: string;
  evidence: string;
  unverified: string[] | null;
  services: string[] | null;
  diff: string;
  command: string;
  risks: ProposalRisk[] | null;
  warnings: string[] | null;
  run: string;
  output: string;
  commit: string;
  expires: string;
  canRevert: boolean;
  ask: AskBox;
}

export interface ProposalRisk {
  text: string;
  value: string;
}

export interface ProposalRow {
  id: number;
  href: string;
  service: string;
  stack: string;
  host: string;
  project: string;
  kind: string;
  state: string;
  label: string;
  level: State;
  open: boolean;
  created: string;
  changed: string;
  detail: string;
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
  upHref: string;
  href: string;
  name: string;
  description: string;
  icon: string;
  logo: IconsRef | null;
  iconSet: string;
  iconLocked: boolean;
  url: string;
  state: State;
  reason: string;
  group: string;
  key: string;
  members: MemberRow[] | null;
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
  canBeOff: boolean;
  onDemand: boolean;
  onDemandLocked: boolean;
  host: string;
  cpu: number | null;
  mem: number | null;
  hours: number[] | null;
  proposal: ProposalRow | null;
}

export interface ServiceDetail {
  id: string;
  name: string;
  description: string;
  icon: string;
  logo: IconsRef | null;
  url: string;
  state: State;
  reasons: string[] | null;
  source: string;
  host: string;
  hostGuest: boolean;
  containers: ContainerRow[] | null;
  stackURL: string;
  members: MemberChip[] | null;
  logsURL: string;
  noLogs: string;
  reportURL: string;
  pageURL: string;
  metricsURL: string;
  checks: CheckPanel[] | null;
  events: EventRow[] | null;
  proposal: ProposalRow | null;
  proposalsHref: string;
  ask: AskBox;
}

export interface ServiceLink {
  name: string;
  href: string;
}

export interface SmartRow {
  tempC: number | null;
  device: string;
  model: string;
  serial: string;
  state: State;
  verdict: string;
  temp: string;
  hours: string;
  sectors: string;
  note: string;
  size: string;
  givenTo: string;
}

export interface StackPage {
  host: string;
  project: string;
  base: string;
  dir: string;
  compose: AgentStackFile;
  env: AgentStackFile;
  busy: boolean;
  services: ServiceLink[] | null;
  run: string;
  runName: string;
  err: string;
}

export interface StackUse {
  name: string;
  href: string;
  cpu: string;
  mem: string;
  netRx: string;
  netTx: string;
  logo: IconsRef | null;
  icon: string;
  members: ContainerUse[] | null;
}

export type State = string;

export interface StateEvent {
  ts: GoTime;
  state: string;
  label: string;
  reason?: string;
}

export interface Summary {
  up: number;
  degraded: number;
  down: number;
  unknown: number;
  stopped: number;
}
