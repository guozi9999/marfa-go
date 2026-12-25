import React, { useMemo, useState } from 'react';
import { Alert, App, Button, Card, Col, Row, Space, Statistic, Tag, Typography } from 'antd';
import { ReloadOutlined, SaveOutlined } from '@ant-design/icons';
import { useSpawnsEditor } from './useSpawnsEditor';
import { SpawnFilterBar } from './SpawnFilterBar';
import { SpawnTable } from './SpawnTable';
import { SpawnAddModal } from './SpawnAddModal';
import { SpawnBatchModal } from './SpawnBatchModal';
import { mapTitle } from './utils';
import type { SpawnEntry } from '../../api/types';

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
      // 跳至末页显示新增记录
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
      <div className="page-header-row">
        <div>
          <Space align="center" size={10}>
            <Typography.Title level={3} className="page-title">
              怪物刷新配置
            </Typography.Title>
            {editor.lastApplied === true && <Tag color="success">已热生效</Tag>}
            {editor.lastApplied === false && <Tag color="warning">已落盘（待开服读取）</Tag>}
          </Space>
          <Typography.Paragraph className="page-desc">
            管理各张地图的刷新位置、范围、怪物、数量与间隔（mon_gen.jsonc）；保存时保留原文件 JSONC 注释并自动触发热重载。
          </Typography.Paragraph>
        </div>

        <Space>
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
        </Space>
      </div>

      <Row gutter={[12, 12]} style={{ marginBottom: 16 }}>
        <Col xs={12} sm={6}>
          <Card size="small">
            <Statistic title="刷新点总数" value={editor.config?.spawns.length ?? 0} />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card size="small">
            <Statistic title="当前筛选" value={filteredRows.length} />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card size="small">
            <Statistic
              title="刷怪倍率"
              value={editor.config?.multiplier ?? 1}
              suffix="倍"
            />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card size="small">
            <Statistic
              title="待保存变更"
              value={editor.pendingCount}
              valueStyle={{ color: editor.pendingCount > 0 ? '#1677ff' : undefined }}
              suffix={
                editor.deletedCount > 0 ? (
                  <Typography.Text type="danger" style={{ fontSize: 12 }}>
                    （含删 {editor.deletedCount}）
                  </Typography.Text>
                ) : undefined
              }
            />
          </Card>
        </Col>
      </Row>

      {editor.config && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 12 }}
          message={`目标存量按当前已保存的 ${editor.config.multiplier} 倍刷怪倍率计算（基础数量 × 10 / ${editor.config.rate} × ${editor.config.multiplier}），实际数量受地图可走格限制。`}
        />
      )}

      <Card size="small">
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
