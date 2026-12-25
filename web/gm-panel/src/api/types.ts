export interface ReloadResult {
  applied: boolean;
  reloadError?: string;
}

// --- GM 运营 ---
export interface AdminPlayer {
  id: number;
  name: string;
  level: number;
  map: string;
  x: number;
  y: number;
  gold: number;
  dead: boolean;
}

export interface PlayersResponse {
  connected: boolean;
  players?: AdminPlayer[];
}

export interface DenyItem {
  value: string;
  permanent: boolean;
}

export interface GuildSummary {
  name: string;
  memberCount: number;
}

export interface CastleInfo {
  name: string;
  ownerGuild: string;
  isAtWar: boolean;
  taxRate: number;
  gold: number;
  doorOpen: boolean;
  doorHP: number;
  maxDoorHP: number;
}

export interface OpsResponse {
  connected: boolean;
  denyIP?: DenyItem[];
  denyAccount?: DenyItem[];
  denyChar?: DenyItem[];
  guilds?: GuildSummary[];
  castle?: CastleInfo | null;
  wordFilterEnabled?: boolean;
  notice?: string;
  items?: string[];
  magics?: string[];
  mapNames?: Record<string, string>;
}

// --- 玩法倍率 ---
export interface GameplayRates {
  spawnMultiplier: number;
  lowExpLevel: number;
  lowExpMultiplier: number;
  midExpLevel: number;
  midExpMultiplier: number;
  highExpLevel: number;
  highExpMultiplier: number;
  expMultiplier: number;
  dropMultiplier: number;
  moveSpeed: number;
  attackSpeed: number;
  magicSpeed: number;
  taoistSpeed: number;
}

// --- 刷怪点 ---
export interface SpawnEntry {
  mapName: string;
  x: number;
  y: number;
  name: string;
  range: number;
  count: number;
  interval: number;
}

export interface SpawnEdit {
  row: number;
  mapName?: string;
  name?: string;
  x?: number;
  y?: number;
  range?: number;
  count?: number;
  interval?: number;
}

export interface SpawnsResponse {
  spawns: SpawnEntry[];
  version: string;
  mapNames: Record<string, string>;
  monsters: string[];
  rate: number;
  multiplier: number;
  defaultMinutes: number;
  maxCount: number;
  maxInterval: number;
}

export interface SaveSpawnsPayload {
  version: string;
  edits?: SpawnEdit[];
  adds?: SpawnEntry[];
  deletes?: number[];
}

export interface SaveSpawnsResponse {
  version: string;
  spawns: SpawnEntry[];
}

// --- 爆率与小极品 ---
export interface DropItem {
  prob: string;
  name: string;
  count?: number;
  minCount?: number;
  maxCount?: number;
  scaleWithRate?: boolean;
  broadcast?: boolean;
}

export interface DropPoolEntry {
  name: string;
  weight: number;
  count?: number;
  minCount?: number;
  maxCount?: number;
  broadcast?: boolean;
}

export interface DropPool {
  name?: string;
  prob: string;
  rolls?: number;
  scaleWithRate?: boolean;
  broadcast?: boolean;
  entries: DropPoolEntry[];
}

export interface DropSummary {
  file: string;
  monster: string;
  itemCount: number;
  poolCount: number;
}

export interface LootBonusSkillInfo {
  id: number;
  name: string;
  job: number;
}

export interface LootBonusSkillEntry {
  id?: number;
  name?: string;
  weight?: number;
  enabled?: boolean;
}

export interface LootBonusConfig {
  enabled?: boolean;
  chance?: number;
  skillWeight?: number;
  statWeight?: number;
  minStat?: number;
  maxStat?: number;
  allowDC?: boolean;
  allowMC?: boolean;
  allowSC?: boolean;
  skills?: LootBonusSkillEntry[];
}

export interface DropsListResponse {
  tables: DropSummary[];
  monsters: string[];
  items: string[];
  lootBonus: LootBonusConfig;
  lootBonusExists: boolean;
  allLootSkills: LootBonusSkillInfo[];
  maxLootStat: number;
}

export interface DropFileResponse {
  file: string;
  monster: string;
  items: DropItem[];
  pools?: DropPool[];
}

// --- 物品与技能 ---
export interface ItemDef {
  idx: number;
  name: string;
  stdMode: number;
  shape: number;
  weight: number;
  looks: number;
  duraMax: number;
  ac: number;
  acMax: number;
  mac: number;
  macMax: number;
  dc: number;
  dcMax: number;
  mc: number;
  mcMax: number;
  sc: number;
  scMax: number;
  need: number;
  needLevel: number;
  price: number;
  source: number;
  aniCount: number;
  reserved: number;
  overLap: number;
  hp: number;
  mp: number;
  light: number;
}

export interface ItemsResponse {
  version: string;
  items: ItemDef[];
}

export interface MagicDef {
  magId: number;
  magName: string;
  effectType: number;
  effect: number;
  spell: number;
  defSpell: number;
  power: number;
  maxPower: number;
  job: number;
  needL1: number;
  delay: number;
  defPower: number;
  defMaxPower: number;
  maxTrainLv: number;
}

export interface MagicsResponse {
  version: string;
  magic: MagicDef[];
}

// --- 怪物 ---
export interface MonsterDef {
  name: string;
  race: number;
  raceImg: number;
  appr: number;
  lvl: number;
  undead: number;
  exp: number;
  hp: number;
  ac: number;
  mac: number;
  dc: number;
  dcMax: number;
  mc: number;
  sc: number;
  speed: number;
  hit: number;
  viewRange: number;
  coolEye: number;
  walkSpeed: number;
  attackSpd: number;
  walkStep: number;
  walkWait: number;
  slave: string;
  magId: number;
  ai?: string;
  script?: string;
  dropMultiplier?: number;
  announceSpawn?: string;
  announceKill?: string;
}

export interface AIOption {
  value: string;
  label: string;
}

export interface MonstersResponse {
  version: string;
  monsters: MonsterDef[];
  aiOptions: AIOption[];
}

// --- NPC 与商店 ---
export interface NpcDef {
  name: string;
  race: number;
  mapName: string;
  x: number;
  y: number;
  face: number;
  body: number;
}

export interface MerchantDef {
  id: string;
  mapName: string;
  x: number;
  y: number;
  name: string;
  face: number;
  body: number;
  castle: number;
}

export interface ShopGood {
  itemName: string;
  count: number;
  refillTime: number;
}

export interface NpcsResponse {
  version: string;
  npcs: NpcDef[];
  merchants: MerchantDef[];
  mapNames: Record<string, string>;
  items: string[];
}

export interface NpcScriptResponse {
  kind: 'merchant' | 'npc';
  key: string;
  exists: boolean;
  raw: string;
  priceRate: number;
  itemTypes: number[];
  capabilities: string[];
  goods: ShopGood[];
  dialog: string;
}

// --- 地图与传送门 ---
export interface MapInfoEntry {
  index: string;
  name: string;
  props?: string[];
  source?: string;
  entry?: [number, number];
}

export interface MapRouteEntry {
  srcMap: string;
  srcX: number;
  srcY: number;
  dstMap: string;
  dstX: number;
  dstY: number;
}

export interface StartPointEntry {
  mapName: string;
  x: number;
  y: number;
  range: number;
}

export interface MapsResponse {
  version: string;
  maps: MapInfoEntry[];
  routes: MapRouteEntry[];
  startPoints: StartPointEntry[];
}

// --- 传送员 ---
export interface TeleportTown {
  name: string;
  map: string;
  x: number;
  y: number;
}

export interface TeleportRegion {
  key: string;
  title: string;
  minPower: number;
  fee: number;
}

export interface TeleportConfig {
  standardFee?: number;
  deepDungeonFee?: number;
  towns?: TeleportTown[];
  deepDungeonTitles?: Record<string, string>;
  noDirectMaps?: string[];
  regions?: TeleportRegion[];
}

export interface TeleportsResponse {
  exists: boolean;
  config: TeleportConfig;
  mapNames: Record<string, string>;
  defaults: {
    standardFee: number;
    deepDungeonFee: number;
  };
}

// --- 核心参数 ---
export interface ExpTable {
  highLevel: number;
  killMonExpMultiple: number;
  baseExp: number;
  levels: Record<string, number>;
}

export interface AdminEntry {
  name: string;
  level: number;
  ip: string;
}

export interface ServerConfigResponse {
  server: Record<string, Record<string, unknown>>;
  expTable: ExpTable;
  notice: string;
  wordFilter: string;
  admins: AdminEntry[];
  mapNames: Record<string, string>;
  items: string[];
}

// --- Lua 脚本 ---
export interface ScriptSummary {
  name: string;
  size: number;
}

export interface ScriptDetailResponse {
  name: string;
  content: string;
}
