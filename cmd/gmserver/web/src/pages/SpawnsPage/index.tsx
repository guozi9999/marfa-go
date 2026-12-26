import React, { useMemo, useState } from 'react';
import { Alert, App, Button, Card, Col, Popconfirm, Row } from 'antd';
import {
  AimOutlined,
  EditOutlined,
  FilterOutlined,
  ReloadOutlined,
  RollbackOutlined,
  SaveOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons';
import { useSpawnsEditor } from './useSpawnsEditor';
import { SpawnFilterBar } from './SpawnFilterBar';
import { SpawnTable } from './SpawnTable';
import { SpawnAddModal } from './SpawnAddModal';
import { SpawnBatchModal } from './SpawnBatchModal';
import { mapTitle } from './utils';
import type { SpawnEntry } from '../../api/types';
import { KpiCard } from '../../components/KpiCard';
import { PageHeader } from '../../components/PageHeader';
import { useUnsavedGuard } from '../../hooks/useUnsavedGuard';

export const SpawnsPage: React.FC = () => {
  const { modal, message } = App.useApp();
  const editor = useSpawnsEditor();

  const [mapFilter, setMapFilter] = useState('');
  const [monsterFilter, setMonsterFilter] = useState('');
  const [onlyChanged, setOnlyChanged] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(25);
  const [addOpen, setAddOpen] = useState(false);
  const [batchOpen, setBatchOpen] = useState(false);

  const filteredRows = useMemo(() => {
    const q = monsterFilter.trim().toLowerCase();
    return editor.allRows.filter((row) => {
      if (mapFilter && row.mapName.toLowerCase() !== mapFilter) return false;
      if (q && !row.name.toLowerCase().includes(q)) return false;
      if (onlyChanged && !row.isEdited && !row.isDeleted) return false;
      return true;
    });
  }, [editor.allRows, mapFilter, monsterFilter, onlyChanged]);

  const busy = editor.loading || editor.saving;

  useUnsavedGuard(editor.pendingCount > 0, () => {
    if (!busy && editor.pendingCount > 0) void editor.submitChanges();
  });

  const handleReload = () => {
    if (editor.pendingCount === 0) {
      void editor.load();
      return;
    }
    modal.confirm({
      title: '重新加载配置？',
      content: `当前有 ${editor.pendingCount} 条未保存修改，重新加载将会丢弃它们。`,
      okText: '确认重载',
      okButtonProps: { danger: true },
      onOk: () => editor.load(),
    });
  };

  const handleAddSubmit = async (entry: SpawnEntry): Promise<boolean> => {
    const title = mapTitle(entry.mapName, editor.config?.mapNames || {});
    const ok = await editor.submitChanges(
      [entry],
      `已新增刷新点：${title} (${entry.x}, ${entry.y}) ${entry.name} × ${entry.count}。`,
    );
    if (ok) {
      const addedMap = entry.mapName.toLowerCase();
      if (mapFilter && mapFilter !== addedMap) setMapFilter(addedMap);
      if (monsterFilter && !entry.name.toLowerCase().includes(monsterFilter.trim().toLowerCase())) {
        setMonsterFilter('');
      }
      setOnlyChanged(false);
      const estimatedTotal = filteredRows.length + 1;
      setPage(Math.max(1, Math.ceil(estimatedTotal / pageSize)));
    }
    return ok;
  };

  const handleBatchApply = (
    mode: 'set' | 'scale',
    interval?: number,
    count?: number,
  ) => {
    const res = editor.applyBatch(
      filteredRows.map((r) => r.row),
      mode,
      interval,
      count,
    );
    if (res.ok) {
      message.success(`已将批量规则应用到 ${res.count} 条筛选结果，请点击「保存修改」生效。`);
    }
    return res;
  };

  return (
    <div>
      <PageHeader
        title="怪物刷新配置"
        description="管理各张地图的刷新位置、范围、怪物、数量与间隔（mon_gen.jsonc）；保存时保留原文件 JSONC 注释并自动触发热重载。"
        dirty={editor.pendingCount > 0}
        dirtyLabel={`待保存 ${editor.pendingCount} 条`}
        applied={editor.lastApplied}
        extra={
          <>
            {editor.pendingCount > 0 && (
              <Popconfirm
                title={`撤销全部 ${editor.pendingCount} 条未保存修改？`}
                onConfirm={() => {
                  editor.revertAll();
                  message.info('已撤销全部未保存修改');
                }}
              >
                <Button icon={<RollbackOutlined />} disabled={busy}>
                  撤销变更
                </Button>
              </Popconfirm>
            )}
            <Button icon={<ReloadOutlined />} disabled={busy} onClick={handleReload}>
              重新加载
            </Button>
            <Button
              type="primary"
              icon={<SaveOutlined />}
              loading={editor.saving}
              disabled={busy || editor.pendingCount === 0}
              onClick={() => void editor.submitChanges()}
            >
              {editor.pendingCount > 0 ? `保存修改（${editor.pendingCount}）` : '保存修改'}
            </Button>
          </>
        }
      />

      <Row gutter={[14, 14]} style={{ marginBottom: 16 }}>
        <Col xs={12} sm={6}>
          <KpiCard
            title="刷新点总数"
            value={(editor.config?.spawns.length ?? 0).toLocaleString('zh-CN')}
            sub={`覆盖 ${editor.spawnMapOptions.length} 张地图`}
            icon={<AimOutlined />}
            tone="blue"
          />
        </Col>
        <Col xs={12} sm={6}>
          <KpiCard
            title="当前筛选"
            value={filteredRows.length.toLocaleString('zh-CN')}
            sub={mapFilter || monsterFilter || onlyChanged ? '已启用条件筛选' : '显示全部刷新点'}
            icon={<FilterOutlined />}
            tone="slate"
          />
        </Col>
        <Col xs={12} sm={6}>
          <KpiCard
            title="全局刷怪倍率"
            value={`${editor.config?.multiplier ?? 1}×`}
            sub={`基础速率 ${editor.config?.rate ?? 10}`}
            icon={<ThunderboltOutlined />}
            tone="emerald"
          />
        </Col>
        <Col xs={12} sm={6}>
          <KpiCard
            title="待保存变更"
            value={editor.pendingCount}
            sub={
              editor.deletedCount > 0
                ? `含待删除 ${editor.deletedCount} 条`
                : editor.pendingCount > 0
                  ? '按 Ctrl+S 可快捷保存'
                  : '与磁盘文件一致'
            }
            icon={<EditOutlined />}
            tone={editor.pendingCount > 0 ? 'amber' : 'slate'}
            valueColor={editor.pendingCount > 0 ? '#2563eb' : undefined}
          />
        </Col>
      </Row>

      {editor.config && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 14, borderRadius: 10 }}
          message={`目标存量按当前已保存的 ${editor.config.multiplier} 倍刷怪倍率计算（基础数量 × 10 / ${editor.config.rate} × ${editor.config.multiplier}），实际刷出数量受地图可走格限制。`}
        />
      )}

      <Card size="small" className="gm-card">
        <SpawnFilterBar
          mapFilter={mapFilter}
          onMapFilterChange={(v) => {
            setMapFilter(v);
            setPage(1);
          }}
          monsterFilter={monsterFilter}
          onMonsterFilterChange={(v) => {
            setMonsterFilter(v);
            setPage(1);
          }}
          onlyChanged={onlyChanged}
          onOnlyChangedChange={(v) => {
            setOnlyChanged(v);
            setPage(1);
          }}
          mapOptions={editor.spawnMapOptions}
          filteredCount={filteredRows.length}
          pendingCount={editor.pendingCount}
          disabled={busy || !editor.config}
          onOpenAdd={() => setAddOpen(true)}
          onOpenBatch={() => setBatchOpen(true)}
          onClearFilters={() => {
            setMapFilter('');
            setMonsterFilter('');
            setOnlyChanged(false);
            setPage(1);
          }}
        />

        <SpawnTable
          rows={filteredRows}
          loading={editor.loading}
          disabled={busy}
          page={page}
          pageSize={pageSize}
          onPageChange={(p, ps) => {
            setPage(p);
            setPageSize(ps);
          }}
          mapNames={editor.config?.mapNames ?? {}}
          mapOptions={editor.allMapOptions}
          monsterOptions={editor.monsterOptions}
          rate={editor.config?.rate ?? 10}
          multiplier={editor.config?.multiplier ?? 1}
          maxCount={editor.config?.maxCount ?? 100000}
          maxInterval={editor.config?.maxInterval ?? 999999}
          onUpdateRow={editor.updateRow}
          onToggleDelete={editor.toggleDelete}
          onRevertRow={editor.revertRow}
        />
      </Card>

      <SpawnAddModal
        open={addOpen}
        defaultMap={mapFilter}
        mapNames={editor.config?.mapNames ?? {}}
        mapOptions={editor.allMapOptions}
        monsterOptions={editor.monsterOptions}
        maxCount={editor.config?.maxCount ?? 100000}
        maxInterval={editor.config?.maxInterval ?? 999999}
        defaultMinutes={editor.config?.defaultMinutes ?? 10}
        submitting={editor.saving}
        onCancel={() => setAddOpen(false)}
        onSubmit={handleAddSubmit}
      />

      <SpawnBatchModal
        open={batchOpen}
        targetCount={filteredRows.filter((r) => !r.isDeleted).length}
        maxCount={editor.config?.maxCount ?? 100000}
        maxInterval={editor.config?.maxInterval ?? 999999}
        onCancel={() => setBatchOpen(false)}
        onApply={handleBatchApply}
      />
    </div>
  );
};
