import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  App,
  AutoComplete,
  Button,
  Card,
  Checkbox,
  Col,
  Empty,
  Input,
  InputNumber,
  Popconfirm,
  Row,
  Space,
  Switch,
  Table,
  Tabs,
  Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { DeleteOutlined, PlusOutlined, ReloadOutlined, SaveOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { MerchantDef, NpcDef, ShopGood } from '../api/types';

const CAPS = [
  ['buy', '出售商品 (@buy)'],
  ['sell', '回收物品 (@sell)'],
  ['repair', '普通修理 (@repair)'],
  ['s_repair', '特殊修理 (@s_repair)'],
  ['storage', '仓库存入 (@storage)'],
  ['getback', '仓库取出 (@getback)'],
  ['makedrug', '炼药 (@makedrug)'],
  ['upgradenow', '武器升级 (@upgradenow)'],
  ['getbackupgnow', '取回升级武器 (@getbackupgnow)'],
] as const;

interface ScriptEditorState {
  kind: 'merchant' | 'npc';
  key: string;
  label: string;
  exists: boolean;
  priceRate: number;
  itemTypesText: string;
  capabilities: string[];
  goods: ShopGood[];
  dialog: string;
  raw: string;
}

export const NpcsPage: React.FC = () => {
  const { message, modal } = App.useApp();
  const [tab, setTab] = useState<'merchant' | 'npc'>('merchant');
  const [version, setVersion] = useState('');
  const [npcs, setNpcs] = useState<NpcDef[]>([]);
  const [merchants, setMerchants] = useState<MerchantDef[]>([]);
  const [mapNames, setMapNames] = useState<Record<string, string>>({});
  const [itemsCatalog, setItemsCatalog] = useState<string[]>([]);
  const [search, setSearch] = useState('');
  const [dirty, setDirty] = useState(false);
  const [busy, setBusy] = useState(false);

  const [rawMode, setRawMode] = useState(false);
  const [script, setScript] = useState<ScriptEditorState | null>(null);

  const [addName, setAddName] = useState('');
  const [addId, setAddId] = useState('');
  const [addMap, setAddMap] = useState('0');
  const [addX, setAddX] = useState(330);
  const [addY, setAddY] = useState(270);
  const [addBody, setAddBody] = useState(0);

  const loadAll = useCallback(async () => {
    setBusy(true);
    try {
      const data = await gmApi.getNpcs();
      setVersion(data.version || '');
      setNpcs(data.npcs || []);
      setMerchants(data.merchants || []);
      setMapNames(data.mapNames || {});
      setItemsCatalog(data.items || []);
      setDirty(false);
    } catch (err) {
      message.error(`加载 NPC 列表失败：${(err as Error).message}`);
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
  const itemOptions = useMemo(() => itemsCatalog.map((v) => ({ value: v })), [itemsCatalog]);

  const openScript = async (kind: 'merchant' | 'npc', key: string, label: string) => {
    try {
      const data = await gmApi.getNpcScript(kind, key);
      setScript({
        kind,
        key,
        label,
        exists: data.exists,
        priceRate: data.priceRate || 100,
        itemTypesText: (data.itemTypes || []).join(','),
        capabilities: data.capabilities || [],
        goods: data.goods || [],
        dialog: data.dialog || '',
        raw: data.raw || '',
      });
    } catch (err) {
      message.error(`读取脚本失败：${(err as Error).message}`);
    }
  };

  const handleSaveList = async () => {
    setBusy(true);
    try {
      const res = await gmApi.saveNpcs({ version, npcs, merchants });
      setVersion(res.data.version);
      setDirty(false);
      message.success(res.data.applied ? 'NPC 列表已保存并热生效！' : 'NPC 列表已保存（待开服读取）。');
    } catch (err) {
      message.error(`保存 NPC 列表失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  const handleSaveScript = async () => {
    if (!script) return;
    setBusy(true);
    try {
      const itemTypes = script.itemTypesText
        .split(/[,，\s]+/)
        .map((s) => Number(s))
        .filter((n) => Number.isInteger(n) && n >= 0 && !Number.isNaN(n));
      const res = await gmApi.saveNpcScript({
        kind: script.kind,
        key: script.key,
        rawMode,
        raw: script.raw,
        priceRate: script.priceRate || 100,
        itemTypes,
        capabilities: script.capabilities,
        goods: script.goods.filter((g) => (g.itemName || '').trim() !== ''),
        dialog: script.dialog,
      });
      setScript((prev) => (prev ? { ...prev, raw: res.data.raw || '', exists: true } : prev));
      message.success(res.data.applied ? '商店与脚本已保存并热生效！' : '商店与脚本已保存（待开服读取）。');
    } catch (err) {
      message.error(`保存脚本失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  const handleAdd = () => {
    const name = addName.trim();
    const mapName = addMap.trim();
    if (!name || !mapName) {
      message.warning('请填写名称和地图');
      return;
    }
    if (tab === 'merchant') {
      const id = addId.trim() || name;
      setMerchants((prev) => [{ id, name, mapName, x: addX, y: addY, face: 0, body: addBody, castle: 0 }, ...prev]);
    } else {
      setNpcs((prev) => [{ name, race: 0, mapName, x: addX, y: addY, face: 0, body: addBody }, ...prev]);
    }
    setAddName('');
    setAddId('');
    setDirty(true);
    message.info(`已添加「${name}」，请点击「保存 NPC 列表」生效。`);
  };

  const filteredMerchants = useMemo(() => {
    const q = search.trim().toLowerCase();
    return merchants
      .map((item, _idx) => ({ ...item, _idx }))
      .filter((m) => {
        if (!q) return true;
        const mapTitle = mapNames[m.mapName.toLowerCase()] || '';
        return `${m.name} ${m.id} ${m.mapName} ${mapTitle}`.toLowerCase().includes(q);
      });
  }, [merchants, search, mapNames]);

  const filteredNpcs = useMemo(() => {
    const q = search.trim().toLowerCase();
    return npcs
      .map((item, _idx) => ({ ...item, _idx }))
      .filter((n) => {
        if (!q) return true;
        const mapTitle = mapNames[n.mapName.toLowerCase()] || '';
        return `${n.name} ${n.mapName} ${mapTitle}`.toLowerCase().includes(q);
      });
  }, [npcs, search, mapNames]);

  const merchantCols: ColumnsType<MerchantDef & { _idx: number }> = [
    {
      title: '名称',
      width: 115,
      render: (_, r) => (
        <Input size="small" value={r.name} onChange={(e) => {
          setMerchants((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], name: e.target.value }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '脚本ID',
      width: 110,
      render: (_, r) => (
        <Input size="small" value={r.id} onChange={(e) => {
          setMerchants((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], id: e.target.value }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '地图',
      width: 82,
      render: (_, r) => (
        <Input size="small" value={r.mapName} onChange={(e) => {
          setMerchants((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], mapName: e.target.value }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: 'X',
      width: 68,
      render: (_, r) => (
        <InputNumber size="small" min={0} style={{ width: 58 }} value={r.x} onChange={(v) => {
          setMerchants((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], x: v ?? 0 }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: 'Y',
      width: 68,
      render: (_, r) => (
        <InputNumber size="small" min={0} style={{ width: 58 }} value={r.y} onChange={(v) => {
          setMerchants((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], y: v ?? 0 }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '外观',
      width: 66,
      render: (_, r) => (
        <InputNumber size="small" min={0} style={{ width: 54 }} value={r.body} onChange={(v) => {
          setMerchants((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], body: v ?? 0 }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '操作',
      width: 112,
      fixed: 'right',
      render: (_, r) => {
        const key = `${r.id}-${r.mapName}`;
        const active = script?.kind === 'merchant' && script.key === key;
        return (
          <Space size={4}>
            <Button size="small" type={active ? 'primary' : 'default'} onClick={() => void openScript('merchant', key, `${r.name} (${r.mapName})`)}>
              商店
            </Button>
            <Popconfirm title={`删除「${r.name}」？`} onConfirm={() => {
              setMerchants((p) => p.filter((_, i) => i !== r._idx));
              setDirty(true);
            }}>
              <Button size="small" type="text" danger icon={<DeleteOutlined />} />
            </Popconfirm>
          </Space>
        );
      },
    },
  ];

  const npcCols: ColumnsType<NpcDef & { _idx: number }> = [
    {
      title: '名称',
      width: 120,
      render: (_, r) => (
        <Input size="small" value={r.name} onChange={(e) => {
          setNpcs((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], name: e.target.value }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: 'Race',
      width: 68,
      render: (_, r) => (
        <InputNumber size="small" style={{ width: 56 }} value={r.race} onChange={(v) => {
          setNpcs((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], race: v ?? 0 }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '地图',
      width: 82,
      render: (_, r) => (
        <Input size="small" value={r.mapName} onChange={(e) => {
          setNpcs((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], mapName: e.target.value }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: 'X',
      width: 68,
      render: (_, r) => (
        <InputNumber size="small" min={0} style={{ width: 58 }} value={r.x} onChange={(v) => {
          setNpcs((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], x: v ?? 0 }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: 'Y',
      width: 68,
      render: (_, r) => (
        <InputNumber size="small" min={0} style={{ width: 58 }} value={r.y} onChange={(v) => {
          setNpcs((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], y: v ?? 0 }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '外观',
      width: 66,
      render: (_, r) => (
        <InputNumber size="small" min={0} style={{ width: 54 }} value={r.body} onChange={(v) => {
          setNpcs((p) => { const n = [...p]; n[r._idx] = { ...n[r._idx], body: v ?? 0 }; return n; });
          setDirty(true);
        }} />
      ),
    },
    {
      title: '操作',
      width: 112,
      fixed: 'right',
      render: (_, r) => {
        const key = `${r.name}-${r.mapName}`;
        const active = script?.kind === 'npc' && script.key === key;
        return (
          <Space size={4}>
            <Button size="small" type={active ? 'primary' : 'default'} onClick={() => void openScript('npc', key, `${r.name} (${r.mapName})`)}>
              脚本
            </Button>
            <Popconfirm title={`删除「${r.name}」？`} onConfirm={() => {
              setNpcs((p) => p.filter((_, i) => i !== r._idx));
              setDirty(true);
            }}>
              <Button size="small" type="text" danger icon={<DeleteOutlined />} />
            </Popconfirm>
          </Space>
        );
      },
    },
  ];

  return (
    <div>
      <div className="page-header-row">
        <div>
          <Typography.Title level={3} className="page-title">
            NPC 与商店配置
          </Typography.Title>
          <Typography.Paragraph className="page-desc">
            增删改商人/普通 NPC，可视化编辑商店货架（[goods]）、价格比率、功能开关与对话脚本。
          </Typography.Paragraph>
        </div>
        <Space>
          <Button
            icon={<ReloadOutlined />}
            disabled={busy}
            onClick={() => {
              if (!dirty) return void loadAll();
              modal.confirm({ title: '有未保存的 NPC 列表修改，确定重新加载吗？', onOk: () => loadAll() });
            }}
          >
            重新加载
          </Button>
          <Button type="primary" icon={<SaveOutlined />} loading={busy} disabled={!dirty} onClick={() => void handleSaveList()}>
            保存 NPC 列表并热重载
          </Button>
        </Space>
      </div>

      <Row gutter={[16, 16]}>
        <Col xs={24} xl={13}>
          <Card size="small">
            <Tabs
              activeKey={tab}
              onChange={(k) => setTab(k as 'merchant' | 'npc')}
              tabBarExtraContent={
                <Input.Search
                  allowClear
                  size="small"
                  placeholder="搜索名称/ID/地图"
                  style={{ width: 180 }}
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                />
              }
              items={[
                { key: 'merchant', label: `商人 NPC (${merchants.length})` },
                { key: 'npc', label: `普通 NPC (${npcs.length})` },
              ]}
            />

            <Space wrap size={8} style={{ marginBottom: 12 }}>
              <Input size="small" placeholder="名称" style={{ width: 110 }} value={addName} onChange={(e) => setAddName(e.target.value)} />
              {tab === 'merchant' && (
                <Input size="small" placeholder="脚本ID(留空同名称)" style={{ width: 120 }} value={addId} onChange={(e) => setAddId(e.target.value)} />
              )}
              <AutoComplete size="small" placeholder="地图" style={{ width: 90 }} options={mapOptions} value={addMap} onChange={setAddMap} />
              <InputNumber size="small" addonBefore="X" min={0} style={{ width: 88 }} value={addX} onChange={(v) => setAddX(v ?? 0)} />
              <InputNumber size="small" addonBefore="Y" min={0} style={{ width: 88 }} value={addY} onChange={(v) => setAddY(v ?? 0)} />
              <InputNumber size="small" addonBefore="外观" min={0} style={{ width: 92 }} value={addBody} onChange={(v) => setAddBody(v ?? 0)} />
              <Button size="small" type="primary" icon={<PlusOutlined />} onClick={handleAdd}>新增</Button>
            </Space>

            {tab === 'merchant' ? (
              <Table
                rowKey="_idx"
                size="small"
                className="compact-table"
                columns={merchantCols}
                dataSource={filteredMerchants}
                scroll={{ x: 640 }}
                pagination={{ pageSize: 15, showSizeChanger: true }}
              />
            ) : (
              <Table
                rowKey="_idx"
                size="small"
                className="compact-table"
                columns={npcCols}
                dataSource={filteredNpcs}
                scroll={{ x: 620 }}
                pagination={{ pageSize: 15, showSizeChanger: true }}
              />
            )}
          </Card>
        </Col>

        <Col xs={24} xl={11}>
          <Card
            size="small"
            title={
              script
                ? `${script.kind === 'merchant' ? '商店配置' : 'NPC 脚本'}：${script.label}${script.exists ? '' : '（新建）'}`
                : '商店与脚本编辑器'
            }
            extra={
              <Space>
                <Space size={4}>
                  <Switch size="small" checked={rawMode} onChange={setRawMode} />
                  <Typography.Text style={{ fontSize: 12 }}>源码</Typography.Text>
                </Space>
                <Button
                  size="small"
                  type="primary"
                  icon={<SaveOutlined />}
                  loading={busy}
                  disabled={!script}
                  onClick={() => void handleSaveScript()}
                >
                  保存脚本
                </Button>
              </Space>
            }
          >
            {!script ? (
              <Empty description="点击左侧「商店 / 脚本」按钮开始编辑" />
            ) : rawMode ? (
              <Input.TextArea
                className="code-textarea"
                rows={20}
                value={script.raw}
                onChange={(e) => setScript((p) => (p ? { ...p, raw: e.target.value } : p))}
              />
            ) : (
              <Space direction="vertical" size={14} style={{ width: '100%' }}>
                {script.kind === 'merchant' && (
                  <>
                    <Row gutter={12}>
                      <Col span={8}>
                        <Typography.Text type="secondary" style={{ fontSize: 12 }}>价格比率（%100 原价）</Typography.Text>
                        <InputNumber
                          min={55}
                          max={500}
                          style={{ width: '100%', marginTop: 4 }}
                          value={script.priceRate}
                          onChange={(v) => setScript((p) => (p ? { ...p, priceRate: v ?? 100 } : p))}
                        />
                      </Col>
                      <Col span={16}>
                        <Typography.Text type="secondary" style={{ fontSize: 12 }}>可收购/修理 StdMode（逗号分隔）</Typography.Text>
                        <Input
                          style={{ marginTop: 4 }}
                          placeholder="例如 0,3,4,5,6"
                          value={script.itemTypesText}
                          onChange={(e) => setScript((p) => (p ? { ...p, itemTypesText: e.target.value } : p))}
                        />
                      </Col>
                    </Row>

                    <div>
                      <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 6 }}>
                        商人能力开关
                      </Typography.Text>
                      <Checkbox.Group
                        value={script.capabilities}
                        onChange={(vals) => setScript((p) => (p ? { ...p, capabilities: vals as string[] } : p))}
                        options={CAPS.map(([value, label]) => ({ value, label }))}
                      />
                    </div>

                    <div>
                      <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 6 }}>
                        <Typography.Text strong>商店出售道具（[goods]）</Typography.Text>
                        <Button
                          size="small"
                          icon={<PlusOutlined />}
                          onClick={() =>
                            setScript((p) =>
                              p ? { ...p, goods: [...p.goods, { itemName: '', count: 20, refillTime: 1 }] } : p,
                            )
                          }
                        >
                          添加道具
                        </Button>
                      </div>
                      <Table<ShopGood>
                        rowKey={(_, i) => String(i)}
                        size="small"
                        pagination={false}
                        scroll={{ y: 220 }}
                        dataSource={script.goods}
                        columns={[
                          {
                            title: '道具名称',
                            render: (_, g, idx) => (
                              <AutoComplete
                                size="small"
                                style={{ width: '100%' }}
                                value={g.itemName}
                                options={itemOptions}
                                filterOption={(input, opt) =>
                                  opt?.value?.toLowerCase().includes(input.trim().toLowerCase()) ?? false
                                }
                                onChange={(v) =>
                                  setScript((p) => {
                                    if (!p) return p;
                                    const goods = [...p.goods];
                                    goods[idx] = { ...goods[idx], itemName: v };
                                    return { ...p, goods };
                                  })
                                }
                              />
                            ),
                          },
                          {
                            title: '库存',
                            width: 78,
                            render: (_, g, idx) => (
                              <InputNumber
                                size="small"
                                min={1}
                                style={{ width: 64 }}
                                value={g.count}
                                onChange={(v) =>
                                  setScript((p) => {
                                    if (!p) return p;
                                    const goods = [...p.goods];
                                    goods[idx] = { ...goods[idx], count: v ?? 1 };
                                    return { ...p, goods };
                                  })
                                }
                              />
                            ),
                          },
                          {
                            title: '补货(时)',
                            width: 82,
                            render: (_, g, idx) => (
                              <InputNumber
                                size="small"
                                min={1}
                                style={{ width: 64 }}
                                value={g.refillTime}
                                onChange={(v) =>
                                  setScript((p) => {
                                    if (!p) return p;
                                    const goods = [...p.goods];
                                    goods[idx] = { ...goods[idx], refillTime: v ?? 1 };
                                    return { ...p, goods };
                                  })
                                }
                              />
                            ),
                          },
                          {
                            title: '',
                            width: 44,
                            render: (_, __, idx) => (
                              <Button
                                size="small"
                                type="text"
                                danger
                                icon={<DeleteOutlined />}
                                onClick={() =>
                                  setScript((p) =>
                                    p ? { ...p, goods: p.goods.filter((_, i) => i !== idx) } : p,
                                  )
                                }
                              />
                            ),
                          },
                        ]}
                      />
                    </div>
                  </>
                )}

                <div>
                  <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 4 }}>
                    NPC 对话脚本（[@main] 等段落）
                  </Typography.Text>
                  <Input.TextArea
                    className="code-textarea"
                    rows={8}
                    value={script.dialog}
                    onChange={(e) => setScript((p) => (p ? { ...p, dialog: e.target.value } : p))}
                  />
                </div>
              </Space>
            )}
          </Card>
        </Col>
      </Row>
    </div>
  );
};
