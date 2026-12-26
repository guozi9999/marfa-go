import { useCallback, useEffect, useMemo, useState } from 'react';
import { App } from 'antd';
import { gmApi } from '../../api/gm';
import { ApiError } from '../../api/client';
import type { SpawnEdit, SpawnEntry, SpawnsResponse } from '../../api/types';
import { isSameSpawn, normalizeInterval } from './utils';

export interface SpawnRowItem extends SpawnEntry {
  row: number;
  isEdited: boolean;
  isDeleted: boolean;
}

export function useSpawnsEditor() {
  const { message, modal } = App.useApp();
  const [config, setConfig] = useState<SpawnsResponse | null>(null);
  const [edits, setEdits] = useState<Map<number, SpawnEntry>>(() => new Map());
  const [deletes, setDeletes] = useState<Set<number>>(() => new Set());
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [lastApplied, setLastApplied] = useState<boolean | null>(null);

  const pendingCount = useMemo(() => {
    let n = deletes.size;
    for (const row of edits.keys()) {
      if (!deletes.has(row)) n++;
    }
    return n;
  }, [edits, deletes]);

  useEffect(() => {
    if (pendingCount === 0) return;
    const handler = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = '';
    };
    window.addEventListener('beforeunload', handler);
    return () => window.removeEventListener('beforeunload', handler);
  }, [pendingCount]);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await gmApi.getSpawns();
      setConfig(data);
      setEdits(new Map());
      setDeletes(new Set());
      setLastApplied(null);
    } catch (err) {
      message.error(`读取刷新配置失败：${(err as Error).message}`);
    } finally {
      setLoading(false);
    }
  }, [message]);

  useEffect(() => {
    void load();
  }, [load]);

  const getRowValue = useCallback(
    (row: number): SpawnEntry | null => {
      if (!config || !config.spawns[row]) return null;
      const edited = edits.get(row);
      if (edited) return edited;
      const orig = config.spawns[row];
      return { ...orig, interval: normalizeInterval(orig.interval, config.defaultMinutes) };
    },
    [config, edits],
  );

  const updateRow = useCallback(
    (row: number, patch: Partial<SpawnEntry>) => {
      if (!config || !config.spawns[row]) return;
      const orig = config.spawns[row];
      const base = edits.get(row) ?? {
        ...orig,
        interval: normalizeInterval(orig.interval, config.defaultMinutes),
      };
      const next: SpawnEntry = { ...base, ...patch };
      setEdits((prev) => {
        const copy = new Map(prev);
        if (isSameSpawn(orig, next, config.defaultMinutes)) {
          copy.delete(row);
        } else {
          copy.set(row, next);
        }
        return copy;
      });
    },
    [config, edits],
  );

  const toggleDelete = useCallback((row: number) => {
    setDeletes((prev) => {
      const copy = new Set(prev);
      if (copy.has(row)) {
        copy.delete(row);
      } else {
        copy.add(row);
      }
      return copy;
    });
  }, []);

  const revertRow = useCallback((row: number) => {
    setEdits((prev) => {
      if (!prev.has(row)) return prev;
      const copy = new Map(prev);
      copy.delete(row);
      return copy;
    });
    setDeletes((prev) => {
      if (!prev.has(row)) return prev;
      const copy = new Set(prev);
      copy.delete(row);
      return copy;
    });
  }, []);

  const revertAll = useCallback(() => {
    setEdits(new Map());
    setDeletes(new Set());
  }, []);

  const applyBatch = useCallback(
    (
      rows: number[],
      mode: 'set' | 'scale',
      intervalInput?: number,
      countInput?: number,
    ): { ok: boolean; count: number; error?: string } => {
      if (!config) return { ok: false, count: 0, error: '配置尚未加载' };
      if (intervalInput == null && countInput == null) {
        return { ok: false, count: 0, error: '请至少填写间隔或数量之一' };
      }
      const nextChanges: Array<[number, SpawnEntry]> = [];
      for (const row of rows) {
        if (deletes.has(row)) continue;
        const orig = config.spawns[row];
        if (!orig) continue;
        const current = edits.get(row) ?? {
          ...orig,
          interval: normalizeInterval(orig.interval, config.defaultMinutes),
        };
        const calc = (val: number, input?: number) =>
          input == null
            ? val
            : mode === 'scale'
              ? Math.max(1, Math.round((val * input) / 100))
              : input;
        const nextInterval = calc(
          normalizeInterval(current.interval, config.defaultMinutes),
          intervalInput,
        );
        const nextCount = calc(current.count, countInput);
        if (nextInterval < 1 || nextInterval > config.maxInterval) {
          return { ok: false, count: 0, error: `第 ${row + 1} 条计算后的间隔超出范围（1–${config.maxInterval}）` };
        }
        if (nextCount < 1 || nextCount > config.maxCount) {
          return { ok: false, count: 0, error: `第 ${row + 1} 条计算后的数量超出范围（1–${config.maxCount}）` };
        }
        nextChanges.push([row, { ...current, interval: nextInterval, count: nextCount }]);
      }
      setEdits((prev) => {
        const copy = new Map(prev);
        for (const [row, next] of nextChanges) {
          if (isSameSpawn(config.spawns[row], next, config.defaultMinutes)) {
            copy.delete(row);
          } else {
            copy.set(row, next);
          }
        }
        return copy;
      });
      return { ok: true, count: nextChanges.length };
    },
    [config, edits, deletes],
  );

  const buildEditList = useCallback((): SpawnEdit[] => {
    if (!config) return [];
    const list: SpawnEdit[] = [];
    for (const [row, val] of edits.entries()) {
      if (deletes.has(row)) continue;
      const orig = config.spawns[row];
      if (!orig) continue;
      const origInterval = normalizeInterval(orig.interval, config.defaultMinutes);
      const change: SpawnEdit = { row };
      if (val.mapName !== orig.mapName) change.mapName = val.mapName;
      if (val.name !== orig.name) change.name = val.name;
      if (val.x !== orig.x) change.x = val.x;
      if (val.y !== orig.y) change.y = val.y;
      if (val.range !== orig.range) change.range = val.range;
      if (val.count !== orig.count) change.count = val.count;
      if (val.interval !== origInterval) change.interval = val.interval;
      if (Object.keys(change).length > 1) list.push(change);
    }
    return list;
  }, [config, edits, deletes]);

  const submitChanges = useCallback(
    async (adds: SpawnEntry[] = [], customSuccess?: string): Promise<boolean> => {
      if (!config) return false;
      const editList = buildEditList();
      const deleteList = [...deletes].sort((a, b) => a - b);
      if (editList.length === 0 && deleteList.length === 0 && adds.length === 0) {
        message.info('当前没有需要保存的修改');
        return false;
      }

      setSaving(true);
      try {
        const { data, applied } = await gmApi.saveSpawns({
          version: config.version,
          edits: editList.length ? editList : undefined,
          adds: adds.length ? adds : undefined,
          deletes: deleteList.length ? deleteList : undefined,
        });
        setConfig((prev) =>
          prev ? { ...prev, version: data.version, spawns: data.spawns || [] } : prev,
        );
        setEdits(new Map());
        setDeletes(new Set());
        setLastApplied(applied);
        const parts: string[] = [];
        if (adds.length) parts.push(`新增 ${adds.length} 条`);
        if (editList.length) parts.push(`修改 ${editList.length} 条`);
        if (deleteList.length) parts.push(`删除 ${deleteList.length} 条`);
        const base = customSuccess || `已保存（${parts.join('，')}）。`;
        message.success(base + (applied ? '配置已在游戏服务端热生效。' : '游戏服务端未连接，启动时读取。'));
        return true;
      } catch (err) {
        if (err instanceof ApiError && err.status === 409) {
          modal.confirm({
            title: '配置版本冲突',
            content: 'mon_gen.jsonc 已被其他操作修改，当前修改无法覆盖保存。是否立即重新加载最新配置？',
            okText: '重新加载',
            cancelText: '稍后处理',
            onOk: () => load(),
          });
        } else {
          message.error(`保存失败：${(err as Error).message}`);
        }
        return false;
      } finally {
        setSaving(false);
      }
    },
    [config, buildEditList, deletes, message, modal, load],
  );

  const allRows: SpawnRowItem[] = useMemo(() => {
    if (!config) return [];
    return config.spawns.map((orig, row) => {
      const edited = edits.get(row);
      const current = edited ?? {
        ...orig,
        interval: normalizeInterval(orig.interval, config.defaultMinutes),
      };
      return {
        ...current,
        row,
        isEdited: edited !== undefined,
        isDeleted: deletes.has(row),
      };
    });
  }, [config, edits, deletes]);

  const spawnMapOptions = useMemo(() => {
    if (!config) return [];
    const ids = [...new Set(config.spawns.map((s) => s.mapName.toLowerCase()))];
    ids.sort((a, b) =>
      (config.mapNames[a] || a).localeCompare(config.mapNames[b] || b, 'zh-CN', { numeric: true }),
    );
    return ids.map((id) => {
      const title = config.mapNames[id] || (id === 'hero1' ? '魔龙教主刷怪区' : id);
      return {
        value: id,
        label: title === id ? id : `${title} · ${id}`,
      };
    });
  }, [config]);

  const allMapOptions = useMemo(() => {
    if (!config) return [];
    const ids = new Set([
      ...Object.keys(config.mapNames || {}),
      ...config.spawns.map((s) => s.mapName.toLowerCase()),
    ]);
    return [...ids]
      .sort((a, b) =>
        (config.mapNames[a] || a).localeCompare(config.mapNames[b] || b, 'zh-CN', { numeric: true }),
      )
      .map((id) => {
        const title = config.mapNames[id] || (id === 'hero1' ? '魔龙教主刷怪区' : id);
        return {
          value: id,
          label: title === id ? id : `${title} (${id})`,
        };
      });
  }, [config]);

  const monsterOptions = useMemo(() => {
    if (!config) return [];
    const set = new Set(config.monsters || []);
    for (const s of config.spawns) set.add(s.name);
    return [...set]
      .sort((a, b) => a.localeCompare(b, 'zh-CN'))
      .map((name) => ({ value: name, label: name }));
  }, [config]);

  return {
    config,
    allRows,
    loading,
    saving,
    pendingCount,
    editedCount: edits.size,
    deletedCount: deletes.size,
    lastApplied,
    spawnMapOptions,
    allMapOptions,
    monsterOptions,
    load,
    getRowValue,
    updateRow,
    toggleDelete,
    revertRow,
    revertAll,
    applyBatch,
    submitChanges,
  };
}
