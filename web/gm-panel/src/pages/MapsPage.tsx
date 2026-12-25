import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { App, Button, Card, Checkbox, Input, InputNumber, Popconfirm, Space, Table, Tabs, Typography } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { DeleteOutlined, PlusOutlined, ReloadOutlined, SaveOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { MapInfoEntry, MapRouteEntry, StartPointEntry } from '../api/types';

const COMMON_FLAGS = ['SAFE', 'FIGHT', 'NORANDOMMOVE', 'NOPOSITIONMOVE', 'NORECALL', 'MINE', 'DARK', 'DAY'];

export const MapsPage: React.FC = () => {
  const { message, modal } = App.useApp();
  const [version, setVersion] = useState('');
  const [maps, setMaps] = useState<MapInfoEntry[]>([]);
  const [routes, setRoutes] = useState<MapRouteEntry[]>([]);
  const [startPoints, setStartPoints] = useState<StartPointEntry[]>([]);
  const [mapSearch, setMapSearch] = useState('');
  const [routeSearch, setRouteSearch] = useState('');
  const [dirty, setDirty] = useState(false);
  const [busy, setBusy] = useState(false);

  const loadAll = useCallback(async () => {
    setBusy(true);
    try {
      const data = await gmApi.getMaps();
      setVersion(data.version || '');
      setMaps(data.maps || []);
      setRoutes(data.routes || []);
      setStartPoints(data.startPoints || []);
      setDirty(false);
    } catch (err) {
      message.error(`加载地图配置失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  }, [message]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const handleSave = async () => {
    setBusy(true);
    try {
      const res = await gmApi.saveMaps({ version, maps, routes, startPoints });
      setVersion(res.data.version);
      setDirty(false);
      message.success(res.data.applied ? '地图配置已保存并热生效！' : '地图配置已保存（待开服读取）。');
    } catch (err) {
      message.error(`保存失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  const filteredMaps = useMemo(() => {
    const q = mapSearch.trim().toLowerCase();
    return maps
      .map((m, _idx) => ({ ...m, _idx }))
      .filter((m) => !q || `${m.index} ${m.name} ${(m.props || []).join(' ')}`.toLowerCase().includes(q));
  }, [maps, mapSearch]);

  const filteredRoutes = useMemo(() => {
    const q = routeSearch.trim().toLowerCase();
    return routes
      .map((r, _idx) => ({ ...r, _idx }))
      .filter((r) => !q || `${r.srcMap} ${r.dstMap}`.toLowerCase().includes(q));
  }, [routes, routeSearch]);

  const mapCols: ColumnsType<MapInfoEntry & { _idx: number }> = [
    {
      title: '编号',
      width: 100,
      render: (_, r) => (
        <Input size="small" value={r.index} onChange={(e) => {
          setMaps((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], index: e.target.value }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '中文名',
      width: 150,
      render: (_, r) => (
        <Input size="small" value={r.name} onChange={(e) => {
          setMaps((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], name: e.target.value }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '常用标志',
      width: 340,
      render: (_, r) => {
        const upperSet = new Set((r.props || []).map((p) => p.toUpperCase()));
        return (
          <Space wrap size={[4, 2]}>
            {COMMON_FLAGS.map((fl) => (
              <Checkbox
                key={fl}
                checked={upperSet.has(fl)}
                style={{ fontSize: 12 }}
                onChange={(e) => {
                  const list = (r.props || []).filter((p) => p.toUpperCase() !== fl);
                  if (e.target.checked) list.push(fl);
                  setMaps((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], props: list }; return n; });
                  setDirty(true);
                }}
              >
                {fl}
              </Checkbox>
            ))}
          </Space>
        );
      },
    },
    {
      title: '完整 Props',
      render: (_, r) => (
        <Input size="small" value={(r.props || []).join(' ')} onChange={(e) => {
          const val = e.target.value.trim();
          const props = val ? val.split(/\s+/) : [];
          setMaps((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], props }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '复用 Source',
      width: 100,
      render: (_, r) => (
        <Input size="small" placeholder="可选" value={r.source || ''} onChange={(e) => {
          const v = e.target.value.trim() || undefined;
          setMaps((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], source: v }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '',
      width: 50,
      render: (_, r) => (
        <Popconfirm title="删除此地图定义？" onConfirm={() => {
          setMaps((p) => p.filter((_, i) => i !== r._idx));
          setDirty(true);
        }}>
          <Button size="small" type="text" danger icon={<DeleteOutlined />} />
        </Popconfirm>
      ),
    },
  ];

  const routeCols: ColumnsType<MapRouteEntry & { _idx: number }> = [
    {
      title: '源地图',
      render: (_, r) => (
        <Input size="small" value={r.srcMap} onChange={(e) => {
          setRoutes((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], srcMap: e.target.value }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '源 X',
      width: 100,
      render: (_, r) => (
        <InputNumber size="small" min={0} value={r.srcX} onChange={(v) => {
          setRoutes((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], srcX: v ?? 0 }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '源 Y',
      width: 100,
      render: (_, r) => (
        <InputNumber size="small" min={0} value={r.srcY} onChange={(v) => {
          setRoutes((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], srcY: v ?? 0 }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '目标地图',
      render: (_, r) => (
        <Input size="small" value={r.dstMap} onChange={(e) => {
          setRoutes((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], dstMap: e.target.value }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '目标 X',
      width: 100,
      render: (_, r) => (
        <InputNumber size="small" min={0} value={r.dstX} onChange={(v) => {
          setRoutes((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], dstX: v ?? 0 }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '目标 Y',
      width: 100,
      render: (_, r) => (
        <InputNumber size="small" min={0} value={r.dstY} onChange={(v) => {
          setRoutes((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], dstY: v ?? 0 }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '',
      width: 50,
      render: (_, r) => (
        <Button size="small" type="text" danger icon={<DeleteOutlined />} onClick={() => {
          setRoutes((p) => p.filter((_, i) => i !== r._idx));
          setDirty(true);
        }} />
      ),
    },
  ];

  const safeCols: ColumnsType<StartPointEntry> = [
    {
      title: '地图编号',
      render: (_, r, idx) => (
        <Input size="small" style={{ width: 140 }} value={r.mapName} onChange={(e) => {
          setStartPoints((p) => { const n = [...p]; n[idx] = { ...n[idx], mapName: e.target.value }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '中心 X',
      width: 120,
      render: (_, r, idx) => (
        <InputNumber size="small" min={0} value={r.x} onChange={(v) => {
          setStartPoints((p) => { const n = [...p]; n[idx] = { ...n[idx], x: v ?? 0 }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '中心 Y',
      width: 120,
      render: (_, r, idx) => (
        <InputNumber size="small" min={0} value={r.y} onChange={(v) => {
          setStartPoints((p) => { const n = [...p]; n[idx] = { ...n[idx], y: v ?? 0 }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '安全半径',
      width: 120,
      render: (_, r, idx) => (
        <InputNumber size="small" min={1} value={r.range} onChange={(v) => {
          setStartPoints((p) => { const n = [...p]; n[idx] = { ...n[idx], range: v ?? 5 }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '',
      width: 50,
      render: (_, __, idx) => (
        <Button size="small" type="text" danger icon={<DeleteOutlined />} onClick={() => {
          setStartPoints((p) => p.filter((_, i) => i !== idx));
          setDirty(true);
        }} />
      ),
    },
  ];

  return (
    <div>
      <div className="page-header-row">
        <div>
          <Typography.Title level={3} className="page-title">
            地图属性、传送门与安全区
          </Typography.Title>
          <Typography.Paragraph className="page-desc">
            管理 map_info.jsonc、踩点传送门 map_routes.jsonc 与安全区 start_points.jsonc。
          </Typography.Paragraph>
        </div>
        <Space>
          <Button
            icon={<ReloadOutlined />}
            disabled={busy}
            onClick={() => {
              if (!dirty) return void loadAll();
              modal.confirm({ title: '丢弃未保存修改并重新加载？', onOk: () => loadAll() });
            }}
          >
            重新加载
          </Button>
          <Button type="primary" icon={<SaveOutlined />} loading={busy} disabled={!dirty} onClick={() => void handleSave()}>
            保存全部并热重载
          </Button>
        </Space>
      </div>

      <Card size="small">
        <Tabs
          items={[
            {
              key: 'maps',
              label: `地图属性 (${maps.length})`,
              children: (
                <>
                  <Space style={{ width: '100%', justifyContent: 'space-between', marginBottom: 12 }}>
                    <Input.Search
                      allowClear
                      placeholder="搜索地图编号、名称或属性"
                      style={{ width: 260 }}
                      value={mapSearch}
                      onChange={(e) => setMapSearch(e.target.value)}
                    />
                    <Button type="primary" icon={<PlusOutlined />} onClick={() => {
                      setMaps((p) => [{ index: '', name: '新地图', props: [] }, ...p]);
                      setDirty(true);
                    }}>
                      新增地图定义
                    </Button>
                  </Space>
                  <Table
                    rowKey="_idx"
                    size="small"
                    className="compact-table"
                    loading={busy}
                    columns={mapCols}
                    dataSource={filteredMaps}
                    scroll={{ x: 1020 }}
                    pagination={{ pageSize: 25, showSizeChanger: true, showTotal: (t) => `共 ${t} 张地图` }}
                  />
                </>
              ),
            },
            {
              key: 'routes',
              label: `踩点传送门 (${routes.length})`,
              children: (
                <>
                  <Space style={{ width: '100%', justifyContent: 'space-between', marginBottom: 12 }}>
                    <Input.Search
                      allowClear
                      placeholder="搜索源地图或目标地图编号"
                      style={{ width: 260 }}
                      value={routeSearch}
                      onChange={(e) => setRouteSearch(e.target.value)}
                    />
                    <Button type="primary" icon={<PlusOutlined />} onClick={() => {
                      setRoutes((p) => [{ srcMap: '0', srcX: 330, srcY: 270, dstMap: '3', dstX: 330, dstY: 330 }, ...p]);
                      setDirty(true);
                    }}>
                      新增传送门
                    </Button>
                  </Space>
                  <Table
                    rowKey="_idx"
                    size="small"
                    className="compact-table"
                    loading={busy}
                    columns={routeCols}
                    dataSource={filteredRoutes}
                    pagination={{ pageSize: 25, showSizeChanger: true, showTotal: (t) => `共 ${t} 条传送门` }}
                  />
                </>
              ),
            },
            {
              key: 'safe',
              label: `安全区 (${startPoints.length})`,
              children: (
                <>
                  <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 12 }}>
                    <Typography.Text type="secondary">
                      进入安全半径内禁止 PK，并作为回城/复活点候选。
                    </Typography.Text>
                    <Button type="primary" icon={<PlusOutlined />} onClick={() => {
                      setStartPoints((p) => [...p, { mapName: '0', x: 330, y: 270, range: 10 }]);
                      setDirty(true);
                    }}>
                      新增安全区
                    </Button>
                  </div>
                  <Table
                    rowKey={(_, i) => String(i)}
                    size="small"
                    className="compact-table"
                    loading={busy}
                    columns={safeCols}
                    dataSource={startPoints}
                    pagination={false}
                  />
                </>
              ),
            },
          ]}
        />
      </Card>
    </div>
  );
};
