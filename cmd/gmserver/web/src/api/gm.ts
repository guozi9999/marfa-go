import { apiFetch, apiJson, apiPostJson } from './client';
import type {
  DropFileResponse,
  DropItem,
  DropPool,
  DropsListResponse,
  GameplayRates,
  ItemDef,
  ItemsResponse,
  LootBonusConfig,
  MagicDef,
  MagicsResponse,
  MapInfoEntry,
  MapRouteEntry,
  MapsResponse,
  MerchantDef,
  MonsterDef,
  MonstersResponse,
  NpcDef,
  NpcScriptResponse,
  NpcsResponse,
  OpsResponse,
  PlayersResponse,
  ReloadResult,
  SaveSpawnsPayload,
  SaveSpawnsResponse,
  ScriptDetailResponse,
  ScriptSummary,
  ServerConfigResponse,
  ShopGood,
  SpawnsResponse,
  StartPointEntry,
  TeleportConfig,
  TeleportsResponse,
} from './types';

export const gmApi = {
  me: () => apiJson<{ account: string }>('/api/auth/me'),
  logout: () => apiFetch('/logout', { method: 'POST' }),
  reload: (target: string) => apiFetch(`/api/reload/${encodeURIComponent(target)}`, { method: 'POST' }),

  // GM 运营
  getPlayers: () => apiJson<PlayersResponse>('/api/gm/players'),
  getOps: () => apiJson<OpsResponse>('/api/gm/ops'),
  runAction: (body: Record<string, unknown>) => apiPostJson<PlayersResponse>('/api/gm/actions', body),

  // 玩法倍率
  getGameplay: () => apiJson<GameplayRates>('/api/gameplay'),
  getGameplayDefaults: () => apiJson<GameplayRates>('/api/gameplay/defaults'),
  saveGameplay: (rates: GameplayRates) => apiPostJson<void>('/api/gameplay', rates),

  // 刷怪点
  getSpawns: () => apiJson<SpawnsResponse>('/api/spawns'),
  saveSpawns: (payload: SaveSpawnsPayload) => apiPostJson<SaveSpawnsResponse>('/api/spawns', payload),

  // 爆率与小极品
  listDrops: () => apiJson<DropsListResponse>('/api/drops'),
  getDropFile: (file: string) => apiJson<DropFileResponse>(`/api/drops/${encodeURIComponent(file)}`),
  saveDropFile: (payload: { file: string; monster: string; items: DropItem[]; pools: DropPool[] }) =>
    apiPostJson<{ file: string } & ReloadResult>('/api/drops', payload),
  deleteDropFile: (file: string) =>
    apiJson<ReloadResult>(`/api/drops/${encodeURIComponent(file)}`, { method: 'DELETE' }),
  saveLootBonus: (cfg: LootBonusConfig) => apiPostJson<ReloadResult>('/api/loot-bonus', cfg),

  // 物品与技能
  getItems: () => apiJson<ItemsResponse>('/api/items'),
  saveItems: (payload: { version: string; items: ItemDef[] }) =>
    apiPostJson<ItemsResponse & ReloadResult>('/api/items', payload),
  getMagics: () => apiJson<MagicsResponse>('/api/magics'),
  saveMagics: (payload: { version: string; magic: MagicDef[] }) =>
    apiPostJson<MagicsResponse & ReloadResult>('/api/magics', payload),

  // 怪物
  getMonsters: () => apiJson<MonstersResponse>('/api/monsters'),
  saveMonsters: (payload: { version: string; monsters: MonsterDef[] }) =>
    apiPostJson<{ version: string } & ReloadResult>('/api/monsters', payload),

  // NPC / 商店
  getNpcs: () => apiJson<NpcsResponse>('/api/npcs'),
  saveNpcs: (payload: { version: string; npcs: NpcDef[]; merchants: MerchantDef[] }) =>
    apiPostJson<{ version: string } & ReloadResult>('/api/npcs', payload),
  getNpcScript: (kind: 'merchant' | 'npc', key: string) =>
    apiJson<NpcScriptResponse>(`/api/npcs/script?kind=${encodeURIComponent(kind)}&key=${encodeURIComponent(key)}`),
  saveNpcScript: (payload: {
    kind: 'merchant' | 'npc';
    key: string;
    rawMode: boolean;
    raw: string;
    priceRate: number;
    itemTypes: number[];
    capabilities: string[];
    goods: ShopGood[];
    dialog: string;
  }) => apiPostJson<{ ok: boolean; raw: string } & ReloadResult>('/api/npcs/script', payload),

  // 地图
  getMaps: () => apiJson<MapsResponse>('/api/maps'),
  saveMaps: (payload: { version: string; maps: MapInfoEntry[]; routes: MapRouteEntry[]; startPoints: StartPointEntry[] }) =>
    apiPostJson<{ version: string } & ReloadResult>('/api/maps', payload),

  // 传送员
  getTeleports: () => apiJson<TeleportsResponse>('/api/teleports'),
  saveTeleports: (cfg: TeleportConfig) => apiPostJson<ReloadResult>('/api/teleports', cfg),
  resetTeleports: () => apiJson<ReloadResult>('/api/teleports', { method: 'DELETE' }),

  // 核心参数
  getServerConfig: () => apiJson<ServerConfigResponse>('/api/server-config'),
  saveServerConfig: (payload: Record<string, unknown>) =>
    apiPostJson<{ ok: boolean } & ReloadResult>('/api/server-config', payload),

  // Lua 脚本
  listScripts: () => apiJson<{ scripts: ScriptSummary[] }>('/api/scripts'),
  getScript: (name: string) => apiJson<ScriptDetailResponse>(`/api/scripts/${encodeURIComponent(name)}`),
  saveScript: (name: string, content: string) =>
    apiPostJson<{ name: string; saved: boolean } & ReloadResult>(`/api/scripts/${encodeURIComponent(name)}`, { content }),
  deleteScript: (name: string) =>
    apiJson<ReloadResult>(`/api/scripts/${encodeURIComponent(name)}`, { method: 'DELETE' }),
};
