import type { SpawnEntry } from '../../api/types';

export function mapTitle(id: string, mapNames: Record<string, string>): string {
  if (!id) return '';
  const key = id.toLowerCase();
  return mapNames[key] || (key === 'hero1' ? '魔龙教主刷怪区' : id);
}

export function resolveMapId(input: string, mapNames: Record<string, string>): string {
  const raw = (input || '').trim();
  if (!raw) return raw;
  const lower = raw.toLowerCase();
  if (mapNames[lower]) return raw;
  for (const [id, title] of Object.entries(mapNames)) {
    if (title === raw) return id;
  }
  return raw;
}

export function calcTargetStock(count: number, rate: number, multiplier: number): number {
  const safeRate = rate > 0 ? rate : 10;
  return Math.max(1, Math.round((count * 10) / safeRate)) * multiplier;
}

export function normalizeInterval(interval: number, defaultMinutes: number): number {
  return interval > 0 ? interval : defaultMinutes;
}

export function isSameSpawn(a: SpawnEntry, b: SpawnEntry, defaultMinutes: number): boolean {
  return (
    a.mapName === b.mapName &&
    a.name === b.name &&
    a.x === b.x &&
    a.y === b.y &&
    a.range === b.range &&
    a.count === b.count &&
    normalizeInterval(a.interval, defaultMinutes) === normalizeInterval(b.interval, defaultMinutes)
  );
}
