import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Alert,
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
  Tag,
  Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { DeleteOutlined, PlusOutlined, ReloadOutlined, SaveOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { MerchantDef, NpcDef, ShopGood } from '../api/types';
import { PageHeader } from '../components/PageHeader';
import { useUnsavedGuard } from '../hooks/useUnsavedGuard';
import { filterAutoOption, handleSaveError, notifySaveResult } from '../utils/saveFeedback';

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
  const [scriptDirty, setScriptDirty] = useState(false);
  const [applied, setApplied] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);
  const [savingScript, setSavingScript] = useState(false);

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

  const mutateScript = (updater: (prev: ScriptEditorState) => ScriptEditorState) => {
    setScript((p) => (p ? updater(p) : p));
    setScriptDirty(true);
  };

  const openScriptRaw = async (kind: 'merchant' | 'npc', key: string, label: string) => {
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
      setScriptDirty(false);
    } catch (err) {
      message.error(`读取脚本失败：${(err as Error).message}`);
    }
  };

  const openScript = (kind: 'merchant' | 'npc', key: string, label: string) => {
    if (!scriptDirty) {
      void openScriptRaw(kind, key, label);
      return;
    }
    modal.confirm({
      title: '切换商店 / 脚本？',
      content: '右侧编辑器有未保存修改，切换将丢弃这些更改。',
      okText: '放弃并切换',
      okButtonProps: { danger: true },
      onOk: () => openScriptRaw(kind, key, label),
    });
  };

  const handleSaveList = useCallback(async () => {
    setBusy(true);
    try {
      const res = await gmApi.saveNpcs({ version, npcs, merchants });
      setVersion(res.data.version);
      setDirty(false);
      setApplied(res.data.applied);
      notifySaveResult(message, res.data, 'NPC 列表已保存并热生效！', 'NPC 列表已保存（待开服读取）。');
    } catch (err) {
      handleSaveError(err, message, modal, 'npc_list / merchant_list', loadAll);
    } finally {
      setBusy(false);
    }
  }, [version, npcs, merchants, message, modal, loadAll]);

  const handleSaveScript = async () => {
    if (!script) return;
    setSavingScript(true);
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
      setScriptDirty(false);
      notifySaveResult(message, res.data, '商店与脚本已保存并热生效！', '商店与脚本已保存（待开服读取）。');
    } catch (err) {
      message.error(`保存脚本失败：${(err as Error).message}`);
    } finally {
      setSavingScript(false);
    }
  };

  useUnsavedGuard(dirty || scriptDirty, () => {
    if (dirty) void handleSaveList();
  });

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
      width: 102,
      render: (_, r) => (
        <Input
          size="small"
          value={r.name}
          onChange={(e) => {
            setMerchants((p) => {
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
      title: '脚本 ID',
      width: 104,
      render: (_, r) => (
        <Input
          size="small"
          value={r.id}
          onChange={(e) => {
            setMerchants((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], id: e.target.value };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '地图',
      width: 72,
      render: (_, r) => (
        <AutoComplete
          size="small"
          style={{ width: 58 }}
          popupMatchSelectWidth={false}
          options={mapOptions}
          filterOption={filterAutoOption}
          value={r.mapName}
          onChange={(v) => {
            setMerchants((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], mapName: v };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: 'X',
      width: 62,
      render: (_, r) => (
        <InputNumber
          size="small"
          min={0}
          className="tabular-nums"
          style={{ width: 50 }}
          value={r.x}
          onChange={(v) => {
            setMerchants((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], x: v ?? 0 };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: 'Y',
      width: 62,
      render: (_, r) => (
        <InputNumber
          size="small"
          min={0}
          className="tabular-nums"
          style={{ width: 50 }}
          value={r.y}
          onChange={(v) => {
            setMerchants((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], y: v ?? 0 };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '外观',
      width: 58,
      render: (_, r) => (
        <InputNumber
          size="small"
          min={0}
          className="tabular-nums"
          style={{ width: 46 }}
          value={r.body}
          onChange={(v) => {
            setMerchants((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], body: v ?? 0 };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '操作',
      width: 96,
      align: 'center',
      fixed: 'right',
      render: (_, r) => {
        const key = `${r.id}-${r.mapName}`;
        const active = script?.kind === 'merchant' && script.key === key;
        return (
          <Space size={4}>
            <Button
              size="small"
              type={active ? 'primary' : 'default'}
              onClick={() => openScript('merchant', key, `${r.name} (${r.mapName})`)}
            >
              商店
            </Button>
            <Popconfirm
              title={`删除「${r.name}」？`}
              onConfirm={() => {
                setMerchants((p) => p.filter((_, i) => i !== r._idx));
                setDirty(true);
              }}
            >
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
      width: 132,
      render: (_, r) => (
        <Input
          size="small"
          value={r.name}
          onChange={(e) => {
            setNpcs((p) => {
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
      title: 'Race',
      width: 70,
      render: (_, r) => (
        <InputNumber
          size="small"
          className="tabular-nums"
          style={{ width: 56 }}
          value={r.race}
          onChange={(v) => {
            setNpcs((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], race: v ?? 0 };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '地图',
      width: 88,
      render: (_, r) => (
        <AutoComplete
          size="small"
          style={{ width: 72 }}
          popupMatchSelectWidth={false}
          options={mapOptions}
          filterOption={filterAutoOption}
          value={r.mapName}
          onChange={(v) => {
            setNpcs((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], mapName: v };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: 'X',
      width: 72,
      render: (_, r) => (
        <InputNumber
          size="small"
          min={0}
          className="tabular-nums"
          style={{ width: 58 }}
          value={r.x}
          onChange={(v) => {
            setNpcs((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], x: v ?? 0 };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: 'Y',
      width: 72,
      render: (_, r) => (
        <InputNumber
          size="small"
          min={0}
          className="tabular-nums"
          style={{ width: 58 }}
          value={r.y}
          onChange={(v) => {
            setNpcs((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], y: v ?? 0 };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '外观',
      width: 70,
      render: (_, r) => (
        <InputNumber
          size="small"
          min={0}
          className="tabular-nums"
          style={{ width: 54 }}
          value={r.body}
          onChange={(v) => {
            setNpcs((p) => {
              const n = [...p];
              n[r._idx] = { ...n[r._idx], body: v ?? 0 };
              return n;
            });
            setDirty(true);
          }}
        />
      ),
    },
    {
      title: '操作',
      width: 108,
      align: 'center',
      fixed: 'right',
      render: (_, r) => {
        const key = `${r.name}-${r.mapName}`;
        const active = script?.kind === 'npc' && script.key === key;
        return (
          <Space size={4}>
            <Button
              size="small"
              type={active ? 'primary' : 'default'}
              onClick={() => openScript('npc', key, `${r.name} (${r.mapName})`)}
            >
              脚本
            </Button>
            <Popconfirm
              title={`删除「${r.name}」？`}
              onConfirm={() => {
                setNpcs((p) => p.filter((_, i) => i !== r._idx));
                setDirty(true);
              }}
            >
              <Button size="small" type="text" danger icon={<DeleteOutlined />} />
            </Popconfirm>
          </Space>
        );
      },
    },
  ];

  return (
    <div>
      <PageHeader
        title="NPC 与商店配置"
        description="增删改商人 / 普通 NPC，可视化编辑商店货架（[goods]）、价格比率、功能开关与对话脚本。"
        dirty={dirty || scriptDirty}
        dirtyLabel={dirty && scriptDirty ? '列表与脚本均未保存' : dirty ? 'NPC 列表未保存' : '右侧脚本未保存'}
        applied={applied}
        extra={
          <>
            <Button
              icon={<ReloadOutlined />}
              disabled={busy}
              onClick={() => {
                if (!dirty) return void loadAll();
                modal.confirm({
                  title: '有未保存的 NPC 列表修改，确定重新加载吗？',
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
              onClick={() => void handleSaveList()}
            >
              保存 NPC 列表并热重载
            </Button>
          </>
        }
      />

      <Row gutter={[16, 16]} align="top">
        <Col xs={24} xl={13}>
          <Card size="small" className="gm-card">
            <Tabs
              activeKey={tab}
              onChange={(k) => setTab(k as 'merchant' | 'npc')}
              tabBarExtraContent={
                <Input.Search
                  allowClear
                  size="small"
                  placeholder="搜索名称 / ID / 地图"
                  style={{ width: 190 }}
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                />
              }
              items={[
                { key: 'merchant', label: `商人 NPC (${merchants.length})` },
                { key: 'npc', label: `普通 NPC (${npcs.length})` },
              ]}
            />

            <div className="subtle-panel" style={{ marginBottom: 12 }}>
              <Row gutter={[8, 8]} align="middle">
                <Col xs={12} sm={6}>
                  <Input
                    size="small"
                    placeholder="NPC 名称"
                    value={addName}
                    onChange={(e) => setAddName(e.target.value)}
                  />
                </Col>
                {tab === 'merchant' && (
                  <Col xs={12} sm={6}>
                    <Input
                      size="small"
                      placeholder="脚本ID (可选)"
                      value={addId}
                      onChange={(e) => setAddId(e.target.value)}
                    />
                  </Col>
                )}
                <Col xs={8} sm={4}>
                  <AutoComplete
                    size="small"
                    style={{ width: '100%' }}
                    popupMatchSelectWidth={false}
                    placeholder="地图"
                    options={mapOptions}
                    filterOption={filterAutoOption}
                    value={addMap}
                    onChange={setAddMap}
                  />
                </Col>
                <Col xs={8} sm={4}>
                  <Space.Compact size="small" style={{ width: '100%' }}>
                    <span className="inline-field-label">X</span>
                    <InputNumber
                      size="small"
                      min={0}
                      style={{ width: '100%' }}
                      value={addX}
                      onChange={(v) => setAddX(v ?? 0)}
                    />
                  </Space.Compact>
                </Col>
                <Col xs={8} sm={4}>
                  <Space.Compact size="small" style={{ width: '100%' }}>
                    <span className="inline-field-label">Y</span>
                    <InputNumber
                      size="small"
                      min={0}
                      style={{ width: '100%' }}
                      value={addY}
                      onChange={(v) => setAddY(v ?? 0)}
                    />
                  </Space.Compact>
                </Col>
                <Col xs={12} sm={tab === 'merchant' ? 16 : 6}>
                  <Space.Compact size="small" style={{ width: tab === 'merchant' ? 120 : '100%' }}>
                    <span className="inline-field-label">外观</span>
                    <InputNumber
                      size="small"
                      min={0}
                      style={{ width: '100%' }}
                      value={addBody}
                      onChange={(v) => setAddBody(v ?? 0)}
                    />
                  </Space.Compact>
                </Col>
                <Col xs={12} sm={tab === 'merchant' ? 8 : 6} style={{ textAlign: 'right' }}>
                  <Button size="small" type="primary" icon={<PlusOutlined />} onClick={handleAdd}>
                    添加到列表
                  </Button>
                </Col>
              </Row>
            </div>

            {tab === 'merchant' ? (
              <Table
                rowKey="_idx"
                size="small"
                className="compact-table"
                columns={merchantCols}
                dataSource={filteredMerchants}
                scroll={{ x: 560 }}
                pagination={{ pageSize: 15, showSizeChanger: true, hideOnSinglePage: true }}
              />
            ) : (
              <Table
                rowKey="_idx"
                size="small"
                className="compact-table"
                columns={npcCols}
                dataSource={filteredNpcs}
                scroll={{ x: 630 }}
                pagination={{ pageSize: 15, showSizeChanger: true, hideOnSinglePage: true }}
              />
            )}
          </Card>
        </Col>

        <Col xs={24} xl={11}>
          <Card
            size="small"
            className="gm-card"
            title={
              script ? (
                <Space size={6}>
                  <span>
                    {script.kind === 'merchant' ? '商店配置' : 'NPC 脚本'}：{script.label}
                  </span>
                  {!script.exists && (
                    <Tag color="gold" style={{ margin: 0 }}>
                      新建
                    </Tag>
                  )}
                  {scriptDirty && (
                    <Tag color="processing" style={{ margin: 0 }}>
                      未保存
                    </Tag>
                  )}
                </Space>
              ) : (
                '商店与脚本编辑器'
              )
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
                  loading={savingScript}
                  disabled={!script}
                  onClick={() => void handleSaveScript()}
                >
                  保存脚本
                </Button>
              </Space>
            }
          >
            {!script ? (
              <Empty description="点击左侧列表中的「商店」或「脚本」按钮开始编辑" style={{ padding: '56px 0' }} />
            ) : rawMode ? (
              <Space direction="vertical" size={10} style={{ width: '100%' }}>
                {scriptDirty && (
                  <Alert
                    type="info"
                    showIcon
                    message="当前处于源码模式，保存时将以此处完整源码文本直接覆写脚本文件。"
                  />
                )}
                <Input.TextArea
                  className="code-textarea"
                  rows={20}
                  spellCheck={false}
                  value={script.raw}
                  onChange={(e) => mutateScript((p) => ({ ...p, raw: e.target.value }))}
                />
              </Space>
            ) : (
              <Space direction="vertical" size={14} style={{ width: '100%' }}>
                {script.kind === 'merchant' && (
                  <>
                    <Row gutter={12}>
                      <Col span={9}>
                        <span className="field-label">价格比率（%100 原价）</span>
                        <InputNumber
                          min={55}
                          max={500}
                          suffix="%"
                          className="tabular-nums"
                          style={{ width: '100%' }}
                          value={script.priceRate}
                          onChange={(v) => mutateScript((p) => ({ ...p, priceRate: v ?? 100 }))}
                        />
                      </Col>
                      <Col span={15}>
                        <span className="field-label">可收购 / 修理 StdMode（逗号分隔）</span>
                        <Input
                          placeholder="例如 0,3,4,5,6"
                          value={script.itemTypesText}
                          onChange={(e) => mutateScript((p) => ({ ...p, itemTypesText: e.target.value }))}
                        />
                      </Col>
                    </Row>

                    <div>
                      <span className="field-label">商人能力开关</span>
                      <div className="subtle-panel" style={{ padding: '8px 12px' }}>
                        <Checkbox.Group
                          value={script.capabilities}
                          onChange={(vals) => mutateScript((p) => ({ ...p, capabilities: vals as string[] }))}
                          options={CAPS.map(([value, label]) => ({ value, label }))}
                        />
                      </div>
                    </div>

                    <div>
                      <div className="field-section-title">
                        <span>商店出售道具（[goods] · {script.goods.length}）</span>
                        <Button
                          size="small"
                          icon={<PlusOutlined />}
                          onClick={() =>
                            mutateScript((p) => ({
                              ...p,
                              goods: [...p.goods, { itemName: '', count: 20, refillTime: 1 }],
                            }))
                          }
                        >
                          添加道具
                        </Button>
                      </div>
                      <Table<ShopGood>
                        rowKey={(_, i) => String(i)}
                        size="small"
                        className="compact-table"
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
                                popupMatchSelectWidth={false}
                                value={g.itemName}
                                options={itemOptions}
                                filterOption={filterAutoOption}
                                onChange={(v) =>
                                  mutateScript((p) => {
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
                                className="tabular-nums"
                                style={{ width: 64 }}
                                value={g.count}
                                onChange={(v) =>
                                  mutateScript((p) => {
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
                                className="tabular-nums"
                                style={{ width: 64 }}
                                value={g.refillTime}
                                onChange={(v) =>
                                  mutateScript((p) => {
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
                            width: 42,
                            align: 'center',
                            render: (_, __, idx) => (
                              <Button
                                size="small"
                                type="text"
                                danger
                                icon={<DeleteOutlined />}
                                onClick={() =>
                                  mutateScript((p) => ({
                                    ...p,
                                    goods: p.goods.filter((_, i) => i !== idx),
                                  }))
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
                  <span className="field-label">NPC 对话脚本（[@main] 等段落）</span>
                  <Input.TextArea
                    className="code-textarea-light"
                    rows={8}
                    spellCheck={false}
                    value={script.dialog}
                    onChange={(e) => mutateScript((p) => ({ ...p, dialog: e.target.value }))}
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
