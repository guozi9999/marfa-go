import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  App,
  AutoComplete,
  Button,
  Card,
  Input,
  InputNumber,
  Popconfirm,
  Space,
  Table,
  Tabs,
  Tooltip,
  Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { DeleteOutlined, PlusOutlined, ReloadOutlined, SaveOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { MapInfoEntry, MapRouteEntry, StartPointEntry } from '../api/types';
import { PageHeader } from '../components/PageHeader';
import { useUnsavedGuard } from '../hooks/useUnsavedGuard';
import { filterAutoOption, handleSaveError, notifySaveResult } from '../utils/saveFeedback';

const COMMON_FLAGS: Array<{ key: string; label: string; tone?: 'safe' | 'danger' }> = [
  { key: 'SAFE', label: '安全区', tone: 'safe' },
  { key: 'FIGHT', label: 'PK竞技', tone: 'danger' },
  { key: 'NORANDOMMOVE', label: '禁随机' },
  { key: 'NOPOSITIONMOVE', label: '禁定位' },
  { key: 'NORECALL', label: '禁记忆' },
  { key: 'MINE', label: '可挖矿' },
  { key: 'DARK', label: '黑暗' },
  { key: 'DAY', label: '白昼' },
];

export const MapsPage: React.FC = () => {
  const { message, modal } = App.useApp();
  const [version, setVersion] = useState('');
  const [maps, setMaps] = useState<MapInfoEntry[]>([]);
  const [routes, setRoutes] = useState<MapRouteEntry[]>([]);
  const [startPoints, setStartPoints] = useState<StartPointEntry[]>([]);
  const [mapSearch, setMapSearch] = useState('');
  const [routeSearch, setRouteSearch] = useState('');
  const [dirty, setDirty] = useState(false);
  const [applied, setApplied] = useState<boolean | null>(null);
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

  const handleSave = useCallback(async () => {
    setBusy(true);
    try {
      const res = await gmApi.saveMaps({ version, maps, routes, startPoints });
      setVersion(res.data.version);
      setDirty(false);
      setApplied(res.data.applied);
      notifySaveResult(message, res.data, '地图配置已保存并热生效！', '地图配置已保存（待开服读取）。');
    } catch (err) {
      handleSaveError(err, message, modal, '地图配置文件', loadAll);
    } finally {
      setBusy(false);
    }
  }, [version, maps, routes, startPoints, message, modal, loadAll]);

  useUnsavedGuard(dirty, () => void handleSave());

  const mapOptions = useMemo(
    () =>
      maps
        .filter((m) => m.index.trim() !== '')
        .map((m) => ({
          value: m.index,
          label: m.name ? `${m.name} (${m.index})` : m.index,
        })),
    [maps],
  );

  const mapTitleLookup = useMemo(() => {
    const rec: Record<string, string> = {};
    for (const m of maps) {
      if (m.index) rec[m.index.toLowerCase()] = m.name;
    }
    return rec;
  }, [maps]);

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
      .filter((r) => {
        if (!q) return true;
        const sName = mapTitleLookup[r.srcMap.toLowerCase()] || '';
        const dName = mapTitleLookup[r.dstMap.toLowerCase()] || '';
        return `${r.srcMap} ${sName} ${r.dstMap} ${dName}`.toLowerCase().includes(q);
      });
  }, [routes, routeSearch, mapTitleLookup]);

  const mapCols: ColumnsType<MapInfoEntry & { _idx: number }> = [
    {
      title: '编号',
      width: 102,
      render: (_, r) => (
        <Input
          size="small"
          className="tabular-nums"
          value={r.index}
          onChange={(e) => {
            setMaps((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], index: e.target.value };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '中文名',
      width: 152,
      render: (_, r) => (
        <Input
          size="small"
          value={r.name}
          onChange={(e) => {
            setMaps((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], name: e.target.value };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '常用标志（点击切换）',
      width: 340,
      render: (_, r) => {
        const upperSet = new Set((r.props || []).map((p) => p.toUpperCase()));
        return (
          <div className="flag-toggle-grid">
            {COMMON_FLAGS.map((fl) => {
              const active = upperSet.has(fl.key);
              const activeClass = active
                ? fl.tone === 'safe'
                  ? 'active-safe'
                  : fl.tone === 'danger'
                    ? 'active-danger'
                    : 'active'
                : '';
              return (
                <Tooltip key={fl.key} title={fl.key} mouseEnterDelay={0.4}>
                  <button
                    type="button"
                    className={`flag-pill ${activeClass}`}
                    onClick={() => {
                      const list = (r.props || []).filter((p) => p.toUpperCase() !== fl.key);
                      if (!active) list.push(fl.key);
                      setMaps((p) => {
                        const n = [...p];
                        n[r._idx] = { ...n[r._idx], props: list };
                        return n;
                      });
                      setDirty(true);
                    }}
                  >
                    {fl.label}
                  </button>
                </Tooltip>
              );
            })}
          </div>
        );
      },
    },
    {
      title: '完整 Props',
      render: (_, r) => (
        <Input
          size="small"
          value={(r.props || []).join(' ')}
          onChange={(e) => {
            const val = e.target.value.trim();
            const props = val ? val.split(/\s+/) : [];
            setMaps((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], props };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '复用 Source',
      width: 108,
      render: (_, r) => (
        <Input
          size="small"
          placeholder="可选"
          value={r.source || ''}
          onChange={(e) => {
            const v = e.target.value.trim() || undefined;
            setMaps((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], source: v };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '',
      width: 48,
      align: 'center',
      render: (_, r) => (
        <Popconfirm
          title={`删除地图「${r.name || r.index}」定义？`}
          onConfirm={() => {
            setMaps((p) => p.filter((_, i) => i !== r._idx));
            setDirty(true);
          }}
        >
          <Button size="small" type="text" danger icon={<DeleteOutlined />} />
        </Popconfirm>
      ),
    },
  ];

  const routeCols: ColumnsType<MapRouteEntry & { _idx: number }> = [
    {
      title: '源地图',
      render: (_, r) => (
        <div>
          <AutoComplete
            size="small"
            style={{ width: '100%' }}
            popupMatchSelectWidth={false}
            options={mapOptions}
            filterOption={filterAutoOption}
            value={r.srcMap}
            onChange={(v) => {
              setRoutes((p) => {
                const n = [...p];
                n[r._idx] = { ...n[r._idx], srcMap: v };
                return n;
              });
              setDirty(true);
            }}
          />
          {mapTitleLookup[r.srcMap.toLowerCase()] && (
            <Typography.Text type="secondary" style={{ fontSize: 11 }}>
              {mapTitleLookup[r.srcMap.toLowerCase()]}
            </Typography.Text>
          )}
        </div>
      ),
    },
    {
      title: '源 X',
      width: 100,
      render: (_, r) => (
        <InputNumber
          size="small"
          min={0}
          className="tabular-nums"
          style={{ width: 82 }}
          value={r.srcX}
          onChange={(v) => {
            setRoutes((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], srcX: v ?? 0 };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '源 Y',
      width: 100,
      render: (_, r) => (
        <InputNumber
          size="small"
          min={0}
          className="tabular-nums"
          style={{ width: 82 }}
          value={r.srcY}
          onChange={(v) => {
            setRoutes((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], srcY: v ?? 0 };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '目标地图',
      render: (_, r) => (
        <div>
          <AutoComplete
            size="small"
            style={{ width: '100%' }}
            popupMatchSelectWidth={false}
            options={mapOptions}
            filterOption={filterAutoOption}
            value={r.dstMap}
            onChange={(v) => {
              setRoutes((p) => {
                const n = [...p];
                n[r._idx] = { ...n[r._idx], dstMap: v };
                return n;
              });
              setDirty(true);
            }}
          />
          {mapTitleLookup[r.dstMap.toLowerCase()] && (
            <Typography.Text type="secondary" style={{ fontSize: 11 }}>
              {mapTitleLookup[r.dstMap.toLowerCase()]}
            </Typography.Text>
          )}
        </div>
      ),
    },
    {
      title: '目标 X',
      width: 100,
      render: (_, r) => (
        <InputNumber
          size="small"
          min={0}
          className="tabular-nums"
          style={{ width: 82 }}
          value={r.dstX}
          onChange={(v) => {
            setRoutes((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], dstX: v ?? 0 };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '目标 Y',
      width: 100,
      render: (_, r) => (
        <InputNumber
          size="small"
          min={0}
          className="tabular-nums"
          style={{ width: 82 }}
          value={r.dstY}
          onChange={(v) => {
            setRoutes((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], dstY: v ?? 0 };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '',
      width: 48,
      align: 'center',
      render: (_, r) => (
        <Popconfirm
          title="删除此传送门？"
          onConfirm={() => {
            setRoutes((p) => p.filter((_, i) => i !== r._idx));
            setDirty(true);
          }}
        >
          <Button size="small" type="text" danger icon={<DeleteOutlined />} />
        </Popconfirm>
      ),
    },
  ];

  const safeCols: ColumnsType<StartPointEntry> = [
    {
      title: '地图编号',
      render: (_, r, idx) => (
        <Space size={8}>
          <AutoComplete
            size="small"
            style={{ width: 160 }}
            popupMatchSelectWidth={false}
            options={mapOptions}
            filterOption={filterAutoOption}
            value={r.mapName}
            onChange={(v) => {
              setStartPoints((p) => {
                const n = [...p];
                n[idx] = { ...n[idx], mapName: v };
                return n;
              });
              setDirty(true);
            }}
          />
          {mapTitleLookup[r.mapName.toLowerCase()] && (
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              {mapTitleLookup[r.mapName.toLowerCase()]}
            </Typography.Text>
          )}
        </Space>
      ),
    },
    {
      title: '中心 X',
      width: 120,
      render: (_, r, idx) => (
        <InputNumber
          size="small"
          min={0}
          className="tabular-nums"
          style={{ width: 92 }}
          value={r.x}
          onChange={(v) => {
            setStartPoints((p) => {
              const n = [...p];
              n[idx] = { ...n[idx], x: v ?? 0 };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '中心 Y',
      width: 120,
      render: (_, r, idx) => (
        <InputNumber
          size="small"
          min={0}
          className="tabular-nums"
          style={{ width: 92 }}
          value={r.y}
          onChange={(v) => {
            setStartPoints((p) => {
              const n = [...p];
              n[idx] = { ...n[idx], y: v ?? 0 };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '安全半径',
      width: 120,
      render: (_, r, idx) => (
        <InputNumber
          size="small"
          min={1}
          className="tabular-nums"
          style={{ width: 92 }}
          value={r.range}
          onChange={(v) => {
            setStartPoints((p) => {
              const n = [...p];
              n[idx] = { ...n[idx], range: v ?? 5 };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '',
      width: 48,
      align: 'center',
      render: (_, __, idx) => (
        <Popconfirm
          title="删除此安全区？"
          onConfirm={() => {
            setStartPoints((p) => p.filter((_, i) => i !== idx));
            setDirty(true);
          }}
        >
          <Button size="small" type="text" danger icon={<DeleteOutlined />} />
        </Popconfirm>
      ),
    },
  ];

  return (
    <div>
      <PageHeader
        title="地图属性、传送门与安全区"
        description="管理 map_info.jsonc 地图标志、map_routes.jsonc 踩点传送门与 start_points.jsonc 安全区复活点。"
        dirty={dirty}
        applied={applied}
        extra={
          <>
            <Button
              icon={<ReloadOutlined />}
              disabled={busy}
              onClick={() => {
                if (!dirty) return void loadAll();
                modal.confirm({
                  title: '丢弃未保存修改并重新加载？',
                  okText: '确认重载',
                  okButtonProps: { danger: true },
                  onOk: () => loadAll(),
                });
              }}
            >
              重新加载
            </Button>
            <Button
              type="primary"
              icon={<SaveOutlined />}
              loading={busy}
              disabled={!dirty}
              onClick={() => void handleSave()}
            >
              保存全部并热重载
            </Button>
          </>
        }
      />

      <Card size="small" className="gm-card">
        <Tabs
          items={[
            {
              key: 'maps',
              label: `地图属性 (${maps.length})`,
              children: (
                <>
                  <div className="toolbar-row">
                    <Input.Search
                      allowClear
                      placeholder="搜索地图编号、名称或属性"
                      style={{ width: 280 }}
                      value={mapSearch}
                      onChange={(e) => setMapSearch(e.target.value)}
                    />
                    <Button
                      type="primary"
                      icon={<PlusOutlined />}
                      onClick={() => {
                        setMaps((p) => [{ index: '', name: '新地图', props: [] }, ...p]);
                        setDirty(true);
                      }}
                    >
                      新增地图定义
                    </Button>
                  </div>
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
                  <div className="toolbar-row">
                    <Input.Search
                      allowClear
                      placeholder="搜索源地图或目标地图名称 / 编号"
                      style={{ width: 280 }}
                      value={routeSearch}
                      onChange={(e) => setRouteSearch(e.target.value)}
                    />
                    <Button
                      type="primary"
                      icon={<PlusOutlined />}
                      onClick={() => {
                        setRoutes((p) => [
                          { srcMap: '0', srcX: 330, srcY: 270, dstMap: '3', dstX: 330, dstY: 330 },
                          ...p,
                        ]);
                        setDirty(true);
                      }}
                    >
                      新增传送门
                    </Button>
                  </div>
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
                  <div className="toolbar-row">
                    <Typography.Text type="secondary" style={{ fontSize: 13 }}>
                      进入安全半径内禁止 PK，并作为回城 / 复活点候选。
                    </Typography.Text>
                    <Button
                      type="primary"
                      icon={<PlusOutlined />}
                      onClick={() => {
                        setStartPoints((p) => [...p, { mapName: '0', x: 330, y: 270, range: 10 }]);
                        setDirty(true);
                      }}
                    >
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
