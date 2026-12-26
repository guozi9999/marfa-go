import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Alert,
  App,
  AutoComplete,
  Button,
  Card,
  Col,
  Input,
  InputNumber,
  Popconfirm,
  Row,
  Select,
  Space,
  Table,
} from 'antd';
import { DeleteOutlined, PlusOutlined, ReloadOutlined, SaveOutlined, UndoOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { TeleportConfig, TeleportRegion, TeleportTown } from '../api/types';
import { PageHeader } from '../components/PageHeader';
import { useUnsavedGuard } from '../hooks/useUnsavedGuard';
import { filterAutoOption, notifySaveResult } from '../utils/saveFeedback';

interface DeepTitleRow {
  id: string;
  title: string;
}

export const TeleportsPage: React.FC = () => {
  const { message, modal } = App.useApp();
  const [exists, setExists] = useState(false);
  const [mapNames, setMapNames] = useState<Record<string, string>>({});
  const [defaults, setDefaults] = useState({ standardFee: 2000, deepDungeonFee: 200000 });
  const [standardFee, setStandardFee] = useState<number | null>(null);
  const [deepDungeonFee, setDeepDungeonFee] = useState<number | null>(null);
  const [noDirectMaps, setNoDirectMaps] = useState<string[]>([]);
  const [towns, setTowns] = useState<TeleportTown[]>([]);
  const [regions, setRegions] = useState<TeleportRegion[]>([]);
  const [deepTitles, setDeepTitles] = useState<DeepTitleRow[]>([]);
  const [dirty, setDirty] = useState(false);
  const [applied, setApplied] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);

  const loadAll = useCallback(async () => {
    setBusy(true);
    try {
      const data = await gmApi.getTeleports();
      setExists(data.exists);
      setMapNames(data.mapNames || {});
      if (data.defaults) {
        setDefaults({
          standardFee: data.defaults.standardFee ?? 2000,
          deepDungeonFee: data.defaults.deepDungeonFee ?? 200000,
        });
      }
      const c = data.config || {};
      setStandardFee(c.standardFee ?? null);
      setDeepDungeonFee(c.deepDungeonFee ?? null);
      setNoDirectMaps(c.noDirectMaps || []);
      setTowns((c.towns || []).map((t) => ({ ...t })));
      setRegions((c.regions || []).map((r) => ({ ...r })));
      setDeepTitles(Object.entries(c.deepDungeonTitles || {}).map(([id, title]) => ({ id, title })));
      setDirty(false);
    } catch (err) {
      message.error(`加载传送配置失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  }, [message]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const mapOptions = useMemo(
    () =>
      Object.entries(mapNames).map(([id, title]) => ({
        value: id,
        label: `${title} (${id})`,
      })),
    [mapNames],
  );

  const handleSave = useCallback(async () => {
    setBusy(true);
    try {
      const payload: TeleportConfig = {};
      if (standardFee != null) payload.standardFee = standardFee;
      if (deepDungeonFee != null) payload.deepDungeonFee = deepDungeonFee;
      const nd = noDirectMaps.map((s) => s.trim()).filter(Boolean);
      if (nd.length) payload.noDirectMaps = nd;
      if (towns.length) payload.towns = towns;
      if (regions.length) payload.regions = regions;
      const deepMap: Record<string, string> = {};
      for (const d of deepTitles) {
        if (d.id.trim() && d.title.trim()) deepMap[d.id.trim()] = d.title.trim();
      }
      if (Object.keys(deepMap).length) payload.deepDungeonTitles = deepMap;

      const res = await gmApi.saveTeleports(payload);
      setExists(true);
      setDirty(false);
      setApplied(res.data.applied);
      notifySaveResult(message, res.data, '传送配置已保存并热重载！', '传送配置已保存（待开服读取）。');
    } catch (err) {
      message.error(`保存失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  }, [standardFee, deepDungeonFee, noDirectMaps, towns, regions, deepTitles, message]);

  useUnsavedGuard(dirty, () => void handleSave());

  const handleReset = async () => {
    setBusy(true);
    try {
      const res = await gmApi.resetTeleports();
      await loadAll();
      message.success(res.applied ? '已恢复内置默认并热生效。' : '已删除自定义覆盖文件。');
    } catch (err) {
      message.error(`重置失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <PageHeader
        title="传送员配置"
        description="覆盖传送费用、禁直达地图、城镇站点、区域分组与 BOSS 顶层直达标题（gameplay/teleports.jsonc）。"
        dirty={dirty}
        applied={applied}
        extra={
          <>
            <Popconfirm title="确定删除覆盖文件并恢复内置默认吗？" onConfirm={handleReset}>
              <Button danger icon={<UndoOutlined />} disabled={busy}>
                恢复内置默认
              </Button>
            </Popconfirm>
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
            <Button type="primary" icon={<SaveOutlined />} loading={busy} onClick={() => void handleSave()}>
              保存并热重载
            </Button>
          </>
        }
      />

      <Alert
        type={exists ? 'info' : 'warning'}
        showIcon
        style={{ marginBottom: 16, borderRadius: 10 }}
        message={
          exists
            ? '当前已加载自定义传送覆盖文件 gameplay/teleports.jsonc，留空的分组将沿用内置默认。'
            : '当前使用服务端内置默认传送目录；填写任意项并保存即可生成覆盖文件。'
        }
      />

      <Space direction="vertical" size={16} style={{ width: '100%' }}>
        <Card size="small" className="gm-card" title="基础传送费用与禁直达地图">
          <Row gutter={[16, 12]}>
            <Col xs={24} sm={12} md={6}>
              <span className="field-label">标准 / 城镇传送费（默认 {defaults.standardFee}）</span>
              <InputNumber
                min={0}
                suffix="金币"
                placeholder={String(defaults.standardFee)}
                className="tabular-nums"
                style={{ width: '100%' }}
                value={standardFee}
                onChange={(v) => {
                  setStandardFee(v);
                  setDirty(true);
                }}
              />
            </Col>
            <Col xs={24} sm={12} md={6}>
              <span className="field-label">BOSS 顶层直达费（默认 {defaults.deepDungeonFee}）</span>
              <InputNumber
                min={0}
                suffix="金币"
                placeholder={String(defaults.deepDungeonFee)}
                className="tabular-nums"
                style={{ width: '100%' }}
                value={deepDungeonFee}
                onChange={(v) => {
                  setDeepDungeonFee(v);
                  setDirty(true);
                }}
              />
            </Col>
            <Col xs={24} md={12}>
              <span className="field-label">禁止直达地图编号（可从地图表选择或回车输入）</span>
              <Select
                mode="tags"
                style={{ width: '100%' }}
                placeholder="例如 D10062, 0150"
                value={noDirectMaps}
                options={mapOptions}
                tokenSeparators={[',', '，', ' ']}
                tagRender={({ value, closable, onClose }) => {
                  const id = String(value ?? '');
                  const title = mapNames[id.toLowerCase()];
                  const display = title && title !== id ? `${title} (${id})` : id;
                  return (
                    <span
                      style={{
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: 4,
                        padding: '1px 7px',
                        marginInlineEnd: 4,
                        marginBlock: 2,
                        borderRadius: 5,
                        background: '#f1f5f9',
                        border: '1px solid #e2e8f0',
                        fontSize: 12.5,
                        lineHeight: '20px',
                      }}
                    >
                      <span>{display}</span>
                      {closable && (
                        <span
                          role="button"
                          tabIndex={0}
                          onClick={onClose}
                          style={{ cursor: 'pointer', color: '#64748b', fontSize: 11 }}
                        >
                          ×
                        </span>
                      )}
                    </span>
                  );
                }}
                onChange={(vals) => {
                  setNoDirectMaps(vals);
                  setDirty(true);
                }}
              />
            </Col>
          </Row>
        </Card>

        <Card
          size="small"
          className="gm-card"
          title={`城镇传送站点覆盖（${towns.length ? `已配置 ${towns.length} 个` : '留空沿用内置 11 城'}）`}
          extra={
            <Button
              size="small"
              icon={<PlusOutlined />}
              onClick={() => {
                setTowns((p) => [...p, { name: '', map: '0', x: 329, y: 270 }]);
                setDirty(true);
              }}
            >
              添加城镇
            </Button>
          }
        >
          <Table
            rowKey={(_, i) => String(i)}
            size="small"
            className="compact-table"
            pagination={false}
            dataSource={towns}
            columns={[
              {
                title: '城镇名称',
                render: (_, t, idx) => (
                  <Input
                    size="small"
                    value={t.name}
                    onChange={(e) => {
                      setTowns((p) => {
                        const n = [...p];
                        n[idx] = { ...n[idx], name: e.target.value };
                        return n;
                      });
                      setDirty(true);
                    }}
                  />
                ),
              },
              {
                title: '地图编号',
                width: 180,
                render: (_, t, idx) => (
                  <AutoComplete
                    size="small"
                    style={{ width: '100%' }}
                    popupMatchSelectWidth={false}
                    options={mapOptions}
                    filterOption={filterAutoOption}
                    value={t.map}
                    onChange={(v) => {
                      setTowns((p) => {
                        const n = [...p];
                        n[idx] = { ...n[idx], map: v };
                        return n;
                      });
                      setDirty(true);
                    }}
                  />
                ),
              },
              {
                title: 'X',
                width: 100,
                render: (_, t, idx) => (
                  <InputNumber
                    size="small"
                    min={0}
                    className="tabular-nums"
                    style={{ width: 82 }}
                    value={t.x}
                    onChange={(v) => {
                      setTowns((p) => {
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
                title: 'Y',
                width: 100,
                render: (_, t, idx) => (
                  <InputNumber
                    size="small"
                    min={0}
                    className="tabular-nums"
                    style={{ width: 82 }}
                    value={t.y}
                    onChange={(v) => {
                      setTowns((p) => {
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
                title: '',
                width: 48,
                align: 'center',
                render: (_, __, idx) => (
                  <Button
                    size="small"
                    type="text"
                    danger
                    icon={<DeleteOutlined />}
                    onClick={() => {
                      setTowns((p) => p.filter((_, i) => i !== idx));
                      setDirty(true);
                    }}
                  />
                ),
              },
            ]}
          />
        </Card>

        <Row gutter={[16, 16]} align="stretch">
          <Col xs={24} xl={12}>
            <Card
              size="small"
              className="gm-card gm-card-full"
              title={`区域分档与统一收费（${regions.length ? `${regions.length} 组` : '默认 6 组'}）`}
              extra={
                <Button
                  size="small"
                  icon={<PlusOutlined />}
                  onClick={() => {
                    setRegions((p) => [...p, { key: 'custom', title: '自定义区域', minPower: 0, fee: 2000 }]);
                    setDirty(true);
                  }}
                >
                  添加区域
                </Button>
              }
            >
              <Table
                rowKey={(_, i) => String(i)}
                size="small"
                className="compact-table"
                pagination={false}
                dataSource={regions}
                columns={[
                  {
                    title: '分组键',
                    width: 105,
                    render: (_, r, idx) => (
                      <Input
                        size="small"
                        value={r.key}
                        onChange={(e) => {
                          setRegions((p) => {
                            const n = [...p];
                            n[idx] = { ...n[idx], key: e.target.value };
                            return n;
                          });
                          setDirty(true);
                        }}
                      />
                    ),
                  },
                  {
                    title: '中文标题',
                    render: (_, r, idx) => (
                      <Input
                        size="small"
                        value={r.title}
                        onChange={(e) => {
                          setRegions((p) => {
                            const n = [...p];
                            n[idx] = { ...n[idx], title: e.target.value };
                            return n;
                          });
                          setDirty(true);
                        }}
                      />
                    ),
                  },
                  {
                    title: '强度',
                    width: 86,
                    render: (_, r, idx) => (
                      <InputNumber
                        size="small"
                        min={0}
                        className="tabular-nums"
                        style={{ width: 70 }}
                        value={r.minPower}
                        onChange={(v) => {
                          setRegions((p) => {
                            const n = [...p];
                            n[idx] = { ...n[idx], minPower: v ?? 0 };
                            return n;
                          });
                          setDirty(true);
                        }}
                      />
                    ),
                  },
                  {
                    title: '费用',
                    width: 96,
                    render: (_, r, idx) => (
                      <InputNumber
                        size="small"
                        min={0}
                        className="tabular-nums"
                        style={{ width: 80 }}
                        value={r.fee}
                        onChange={(v) => {
                          setRegions((p) => {
                            const n = [...p];
                            n[idx] = { ...n[idx], fee: v ?? 0 };
                            return n;
                          });
                          setDirty(true);
                        }}
                      />
                    ),
                  },
                  {
                    title: '',
                    width: 42,
                    align: 'center',
                    render: (_, __, idx) => (
                      <Button
                        size="small"
                        type="text"
                        danger
                        icon={<DeleteOutlined />}
                        onClick={() => {
                          setRegions((p) => p.filter((_, i) => i !== idx));
                          setDirty(true);
                        }}
                      />
                    ),
                  },
                ]}
              />
            </Card>
          </Col>

          <Col xs={24} xl={12}>
            <Card
              size="small"
              className="gm-card gm-card-full"
              title={`BOSS 顶层展示名称（${deepTitles.length ? `${deepTitles.length} 处` : '默认 22 处'}）`}
              extra={
                <Button
                  size="small"
                  icon={<PlusOutlined />}
                  onClick={() => {
                    setDeepTitles((p) => [...p, { id: '', title: '' }]);
                    setDirty(true);
                  }}
                >
                  添加映射
                </Button>
              }
            >
              <Table
                rowKey={(_, i) => String(i)}
                size="small"
                className="compact-table"
                pagination={false}
                dataSource={deepTitles}
                columns={[
                  {
                    title: '地图编号',
                    width: 150,
                    render: (_, d, idx) => (
                      <AutoComplete
                        size="small"
                        style={{ width: '100%' }}
                        popupMatchSelectWidth={false}
                        options={mapOptions}
                        filterOption={filterAutoOption}
                        value={d.id}
                        onChange={(v) => {
                          setDeepTitles((p) => {
                            const n = [...p];
                            n[idx] = { ...n[idx], id: v };
                            return n;
                          });
                          setDirty(true);
                        }}
                      />
                    ),
                  },
                  {
                    title: '显示标题',
                    render: (_, d, idx) => (
                      <Input
                        size="small"
                        value={d.title}
                        onChange={(e) => {
                          setDeepTitles((p) => {
                            const n = [...p];
                            n[idx] = { ...n[idx], title: e.target.value };
                            return n;
                          });
                          setDirty(true);
                        }}
                      />
                    ),
                  },
                  {
                    title: '',
                    width: 42,
                    align: 'center',
                    render: (_, __, idx) => (
                      <Button
                        size="small"
                        type="text"
                        danger
                        icon={<DeleteOutlined />}
                        onClick={() => {
                          setDeepTitles((p) => p.filter((_, i) => i !== idx));
                          setDirty(true);
                        }}
                      />
                    ),
                  },
                ]}
              />
            </Card>
          </Col>
        </Row>
      </Space>
    </div>
  );
};
