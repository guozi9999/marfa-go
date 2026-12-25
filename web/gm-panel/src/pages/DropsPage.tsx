import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  App,
  AutoComplete,
  Button,
  Card,
  Checkbox,
  Col,
  Collapse,
  Empty,
  Input,
  InputNumber,
  Popconfirm,
  Row,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { DeleteOutlined, PlusOutlined, SaveOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type {
  DropItem,
  DropPool,
  DropSummary,
  LootBonusConfig,
  LootBonusSkillInfo,
} from '../api/types';

interface EditingDrop {
  file: string;
  isNew: boolean;
  monster: string;
  items: DropItem[];
  pools: DropPool[];
}

interface SkillRowState {
  id: number;
  name: string;
  job: number;
  enabled: boolean;
  weight: number;
}

const JOB_NAMES = ['战士', '法师', '道士'];

export const DropsPage: React.FC = () => {
  const { message } = App.useApp();
  const [tables, setTables] = useState<DropSummary[]>([]);
  const [monsters, setMonsters] = useState<string[]>([]);
  const [itemsCatalog, setItemsCatalog] = useState<string[]>([]);
  const [search, setSearch] = useState('');
  const [current, setCurrent] = useState<EditingDrop | null>(null);
  const [busy, setBusy] = useState(false);

  // 小极品状态
  const [maxLootStat, setMaxLootStat] = useState(100);
  const [bonus, setBonus] = useState<LootBonusConfig>({
    enabled: true,
    skillWeight: 1,
    statWeight: 1,
    minStat: 0,
    maxStat: 20,
    allowDC: true,
    allowMC: true,
    allowSC: true,
  });
  const [skillStates, setSkillStates] = useState<SkillRowState[]>([]);

  const loadAll = useCallback(async () => {
    try {
      const data = await gmApi.listDrops();
      setTables(data.tables || []);
      setMonsters(data.monsters || []);
      setItemsCatalog(data.items || []);
      setMaxLootStat(data.maxLootStat || 100);
      const lb = data.lootBonus || {};
      setBonus({
        enabled: lb.enabled !== false,
        chance: lb.chance,
        skillWeight: lb.skillWeight ?? 1,
        statWeight: lb.statWeight ?? 1,
        minStat: lb.minStat ?? 0,
        maxStat: lb.maxStat ?? 20,
        allowDC: lb.allowDC !== false,
        allowMC: lb.allowMC !== false,
        allowSC: lb.allowSC !== false,
      });
      const cfg = lb.skills || [];
      const useCustom = cfg.length > 0;
      const byId = new Map(cfg.filter((c) => c.id).map((c) => [c.id!, c]));
      const byName = new Map(cfg.filter((c) => c.name).map((c) => [c.name!, c]));
      setSkillStates(
        (data.allLootSkills || []).map((s: LootBonusSkillInfo, idx: number) => {
          const match = byId.get(s.id) || byName.get(s.name);
          return {
            id: s.id,
            name: s.name,
            job: s.job,
            enabled: useCustom ? match != null && match.enabled !== false : idx < 5,
            weight: match && (match.weight ?? 0) > 0 ? match.weight! : 1,
          };
        }),
      );
    } catch (err) {
      message.error(`加载爆率列表失败：${(err as Error).message}`);
    }
  }, [message]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const openFile = async (file: string) => {
    try {
      const data = await gmApi.getDropFile(file);
      setCurrent({
        file: data.file,
        isNew: false,
        monster: data.monster,
        items: data.items || [],
        pools: data.pools || [],
      });
    } catch (err) {
      message.error(`打开爆率文件失败：${(err as Error).message}`);
    }
  };

  const handleSaveDrop = async () => {
    if (!current) return;
    setBusy(true);
    try {
      const res = await gmApi.saveDropFile({
        file: current.file.trim(),
        monster: current.monster.trim(),
        items: current.items,
        pools: current.pools,
      });
      setCurrent((prev) => (prev ? { ...prev, file: res.data.file, isNew: false } : prev));
      await loadAll();
      if (res.data.reloadError) {
        message.warning(`已保存，但热重载报错：${res.data.reloadError}`);
      } else {
        message.success(res.data.applied ? '爆率已保存并热生效！' : '爆率已保存（待开服读取）。');
      }
    } catch (err) {
      message.error(`保存失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  const handleDeleteDrop = async () => {
    if (!current || current.isNew) return;
    setBusy(true);
    try {
      const res = await gmApi.deleteDropFile(current.file);
      setCurrent(null);
      await loadAll();
      message.success(res.applied ? '已删除并热重载爆率表。' : '已删除爆率文件。');
    } catch (err) {
      message.error(`删除失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  const handleSaveBonus = async () => {
    setBusy(true);
    try {
      const skills = skillStates
        .filter((s) => s.enabled)
        .map((s) => ({ id: s.id, name: s.name, weight: Math.max(1, s.weight || 1), enabled: true }));
      const payload: LootBonusConfig = {
        ...bonus,
        skills,
      };
      if (payload.chance == null) delete payload.chance;
      const res = await gmApi.saveLootBonus(payload);
      message.success(res.data.applied ? '小极品规则已保存并热生效！' : '小极品规则已保存（待开服读取）。');
    } catch (err) {
      message.error(`保存小极品失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  const filteredTables = useMemo(() => {
    const q = search.trim().toLowerCase();
    return tables.filter(
      (t) => t.monster.toLowerCase().includes(q) || t.file.toLowerCase().includes(q),
    );
  }, [tables, search]);

  const itemOptions = useMemo(() => itemsCatalog.map((v) => ({ value: v })), [itemsCatalog]);
  const monsterOptions = useMemo(() => monsters.map((v) => ({ value: v })), [monsters]);

  const itemColumns: ColumnsType<DropItem> = [
    {
      title: '概率',
      dataIndex: 'prob',
      width: 110,
      render: (val, _, idx) => (
        <Input
          size="small"
          value={val}
          onChange={(e) => {
            setCurrent((prev) => {
              if (!prev) return prev;
              const items = [...prev.items];
              items[idx] = { ...items[idx], prob: e.target.value };
              return { ...prev, items };
            });
          }}
        />
      ),
    },
    {
      title: '物品名称',
      dataIndex: 'name',
      render: (val, _, idx) => (
        <AutoComplete
          size="small"
          style={{ width: '100%' }}
          value={val}
          options={itemOptions}
          filterOption={(input, opt) =>
            opt?.value?.toLowerCase().includes(input.trim().toLowerCase()) ?? false
          }
          onChange={(v) => {
            setCurrent((prev) => {
              if (!prev) return prev;
              const items = [...prev.items];
              items[idx] = { ...items[idx], name: v };
              return { ...prev, items };
            });
          }}
        />
      ),
    },
    {
      title: '最小数',
      width: 86,
      render: (_, row, idx) => (
        <InputNumber
          size="small"
          min={1}
          style={{ width: 72 }}
          value={row.minCount || row.count || 1}
          onChange={(v) => {
            const min = v || 1;
            setCurrent((prev) => {
              if (!prev) return prev;
              const items = [...prev.items];
              const max = Math.max(min, items[idx].maxCount || items[idx].count || min);
              items[idx] = { ...items[idx], minCount: min, maxCount: max, count: max };
              return { ...prev, items };
            });
          }}
        />
      ),
    },
    {
      title: '最大数',
      width: 86,
      render: (_, row, idx) => (
        <InputNumber
          size="small"
          min={1}
          style={{ width: 72 }}
          value={row.maxCount || row.count || 1}
          onChange={(v) => {
            const max = v || 1;
            setCurrent((prev) => {
              if (!prev) return prev;
              const items = [...prev.items];
              items[idx] = { ...items[idx], maxCount: max, count: max };
              return { ...prev, items };
            });
          }}
        />
      ),
    },
    {
      title: '吃倍率',
      width: 120,
      render: (_, row, idx) => (
        <Select
          size="small"
          style={{ width: 108 }}
          value={row.scaleWithRate === true ? 'true' : row.scaleWithRate === false ? 'false' : ''}
          options={[
            { value: '', label: '默认(仅装备)' },
            { value: 'true', label: '强制吃倍率' },
            { value: 'false', label: '不吃倍率' },
          ]}
          onChange={(v) => {
            setCurrent((prev) => {
              if (!prev) return prev;
              const items = [...prev.items];
              items[idx] = {
                ...items[idx],
                scaleWithRate: v === 'true' ? true : v === 'false' ? false : undefined,
              };
              return { ...prev, items };
            });
          }}
        />
      ),
    },
    {
      title: '播报',
      width: 60,
      align: 'center',
      render: (_, row, idx) => (
        <Checkbox
          checked={!!row.broadcast}
          onChange={(e) => {
            setCurrent((prev) => {
              if (!prev) return prev;
              const items = [...prev.items];
              items[idx] = { ...items[idx], broadcast: e.target.checked };
              return { ...prev, items };
            });
          }}
        />
      ),
    },
    {
      title: '',
      width: 48,
      render: (_, __, idx) => (
        <Button
          size="small"
          type="text"
          danger
          icon={<DeleteOutlined />}
          onClick={() => {
            setCurrent((prev) => {
              if (!prev) return prev;
              const items = prev.items.filter((_, i) => i !== idx);
              return { ...prev, items };
            });
          }}
        />
      ),
    },
  ];

  return (
    <div>
      <div className="page-header-row">
        <div>
          <Typography.Title level={3} className="page-title">
            爆率与小极品配置
          </Typography.Title>
          <Typography.Paragraph className="page-desc">
            编辑全局小极品规则（gameplay/loot_bonus.jsonc）以及各怪物爆率表与权重掉落池（mon_items/*.jsonc）。
          </Typography.Paragraph>
        </div>
      </div>

      <Card
        size="small"
        title="全局小极品规则"
        style={{ marginBottom: 16 }}
        extra={
          <Button type="primary" size="small" icon={<SaveOutlined />} loading={busy} onClick={() => void handleSaveBonus()}>
            保存小极品配置
          </Button>
        }
      >
        <Space wrap size={[14, 10]} align="center">
          <Space size={6}>
            <Switch
              checked={bonus.enabled !== false}
              onChange={(v) => setBonus((b) => ({ ...b, enabled: v }))}
            />
            <span>启用小极品</span>
          </Space>
          <Space size={6}>
            <span>触发分母 1/</span>
            <InputNumber
              size="small"
              min={0}
              precision={0}
              placeholder="默认"
              style={{ width: 90 }}
              value={bonus.chance ?? null}
              onChange={(v) => setBonus((b) => ({ ...b, chance: v ?? undefined }))}
            />
          </Space>
          <Space size={6}>
            <span>技能权重</span>
            <InputNumber
              size="small"
              min={0}
              style={{ width: 70 }}
              value={bonus.skillWeight}
              onChange={(v) => setBonus((b) => ({ ...b, skillWeight: v ?? 0 }))}
            />
          </Space>
          <Space size={6}>
            <span>属性权重</span>
            <InputNumber
              size="small"
              min={0}
              style={{ width: 70 }}
              value={bonus.statWeight}
              onChange={(v) => setBonus((b) => ({ ...b, statWeight: v ?? 0 }))}
            />
          </Space>
          <Space size={6}>
            <span>属性范围</span>
            <InputNumber
              size="small"
              min={0}
              max={maxLootStat}
              style={{ width: 66 }}
              value={bonus.minStat}
              onChange={(v) => setBonus((b) => ({ ...b, minStat: v ?? 0 }))}
            />
            <span>~</span>
            <InputNumber
              size="small"
              min={0}
              max={maxLootStat}
              style={{ width: 66 }}
              value={bonus.maxStat}
              onChange={(v) => setBonus((b) => ({ ...b, maxStat: v ?? 0 }))}
            />
          </Space>
          <Checkbox checked={bonus.allowDC !== false} onChange={(e) => setBonus((b) => ({ ...b, allowDC: e.target.checked }))}>攻击</Checkbox>
          <Checkbox checked={bonus.allowMC !== false} onChange={(e) => setBonus((b) => ({ ...b, allowMC: e.target.checked }))}>魔法</Checkbox>
          <Checkbox checked={bonus.allowSC !== false} onChange={(e) => setBonus((b) => ({ ...b, allowSC: e.target.checked }))}>道术</Checkbox>
        </Space>

        <Collapse
          size="small"
          style={{ marginTop: 12 }}
          items={[
            {
              key: 'skills',
              label: `附带技能池配置（已选 ${skillStates.filter((s) => s.enabled).length} / ${skillStates.length}）`,
              children: (
                <div>
                  <Space style={{ marginBottom: 10 }}>
                    <Button size="small" onClick={() => setSkillStates((prev) => prev.map((s, i) => ({ ...s, enabled: i < 5 })))}>
                      仅选经典 5 技能
                    </Button>
                    <Button size="small" onClick={() => setSkillStates((prev) => prev.map((s) => ({ ...s, enabled: true })))}>
                      全选
                    </Button>
                    <Button size="small" onClick={() => setSkillStates((prev) => prev.map((s) => ({ ...s, enabled: false })))}>
                      清空
                    </Button>
                  </Space>
                  <Row gutter={[8, 8]}>
                    {skillStates.map((s, idx) => (
                      <Col xs={24} sm={12} md={8} lg={6} key={s.id}>
                        <div
                          style={{
                            display: 'flex',
                            alignItems: 'center',
                            justifyContent: 'space-between',
                            border: '1px solid #f0f0f0',
                            borderRadius: 6,
                            padding: '4px 8px',
                          }}
                        >
                          <Checkbox
                            checked={s.enabled}
                            onChange={(e) => {
                              setSkillStates((prev) => {
                                const next = [...prev];
                                next[idx] = { ...next[idx], enabled: e.target.checked };
                                return next;
                              });
                            }}
                          >
                            <Tag style={{ marginInlineEnd: 4 }}>{JOB_NAMES[s.job] ?? s.job}</Tag>
                            {s.name}
                          </Checkbox>
                          <InputNumber
                            size="small"
                            min={1}
                            style={{ width: 52 }}
                            value={s.weight}
                            onChange={(v) => {
                              setSkillStates((prev) => {
                                const next = [...prev];
                                next[idx] = { ...next[idx], weight: v ?? 1 };
                                return next;
                              });
                            }}
                          />
                        </div>
                      </Col>
                    ))}
                  </Row>
                </div>
              ),
            },
          ]}
        />
      </Card>

      <div className="split-editor-grid">
        <Card
          size="small"
          title={`爆率文件 (${filteredTables.length})`}
          extra={
            <Button
              size="small"
              type="primary"
              icon={<PlusOutlined />}
              onClick={() =>
                setCurrent({
                  file: '',
                  isNew: true,
                  monster: '',
                  items: [{ prob: '1/10', name: '金币', count: 100, minCount: 100, maxCount: 100 }],
                  pools: [],
                })
              }
            >
              新建
            </Button>
          }
        >
          <Input.Search
            allowClear
            placeholder="搜索怪物或文件名"
            style={{ marginBottom: 8 }}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <div className="editor-list-scroll">
            {filteredTables.length === 0 ? (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无匹配爆率文件" />
            ) : (
              filteredTables.map((t) => (
                <button
                  key={t.file}
                  type="button"
                  className={`editor-list-item${current && !current.isNew && current.file === t.file ? ' active' : ''}`}
                  onClick={() => void openFile(t.file)}
                >
                  <span>{t.monster || t.file}</span>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {t.itemCount}项{t.poolCount ? ` · ${t.poolCount}池` : ''}
                  </Typography.Text>
                </button>
              ))
            )}
          </div>
        </Card>

        <Card
          size="small"
          title={current ? (current.isNew ? '新建怪物爆率表' : `编辑爆率：${current.monster} (${current.file})`) : '爆率编辑器'}
          extra={
            current && (
              <Space>
                {!current.isNew && (
                  <Popconfirm title={`确定删除 ${current.file} 吗？`} onConfirm={handleDeleteDrop}>
                    <Button danger icon={<DeleteOutlined />} disabled={busy}>删除</Button>
                  </Popconfirm>
                )}
                <Button type="primary" icon={<SaveOutlined />} loading={busy} onClick={() => void handleSaveDrop()}>
                  保存并热重载
                </Button>
              </Space>
            )
          }
        >
          {!current ? (
            <Empty description="请在左侧选择怪物爆率表，或点击「新建」" />
          ) : (
            <Space direction="vertical" size={16} style={{ width: '100%' }}>
              <Row gutter={12}>
                <Col xs={24} sm={12}>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    怪物名称（* 表示默认兜底）
                  </Typography.Text>
                  <AutoComplete
                    style={{ width: '100%', marginTop: 4 }}
                    value={current.monster}
                    options={monsterOptions}
                    placeholder="例如 白野猪"
                    filterOption={(input, opt) =>
                      opt?.value?.toLowerCase().includes(input.trim().toLowerCase()) ?? false
                    }
                    onChange={(v) => setCurrent((p) => (p ? { ...p, monster: v } : p))}
                  />
                </Col>
                <Col xs={24} sm={12}>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    文件名（留空自动按怪物名生成）
                  </Typography.Text>
                  <Input
                    style={{ marginTop: 4 }}
                    readOnly={!current.isNew}
                    value={current.file}
                    placeholder="例如 白野猪.jsonc"
                    onChange={(e) => setCurrent((p) => (p ? { ...p, file: e.target.value } : p))}
                  />
                </Col>
              </Row>

              <div>
                <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 8 }}>
                  <Typography.Text strong>常规掉落项</Typography.Text>
                  <Button
                    size="small"
                    icon={<PlusOutlined />}
                    onClick={() =>
                      setCurrent((p) =>
                        p
                          ? {
                              ...p,
                              items: [...p.items, { prob: '1/10', name: '', count: 1, minCount: 1, maxCount: 1 }],
                            }
                          : p,
                      )
                    }
                  >
                    添加掉落项
                  </Button>
                </div>
                <Table<DropItem>
                  rowKey={(_, idx) => String(idx)}
                  size="small"
                  className="compact-table"
                  columns={itemColumns}
                  dataSource={current.items}
                  pagination={false}
                  scroll={{ x: 640 }}
                />
              </div>

              <div>
                <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 8 }}>
                  <Typography.Text strong>权重掉落池（pools）</Typography.Text>
                  <Button
                    size="small"
                    icon={<PlusOutlined />}
                    onClick={() =>
                      setCurrent((p) =>
                        p
                          ? {
                              ...p,
                              pools: [
                                ...p.pools,
                                {
                                  name: `掉落池 ${p.pools.length + 1}`,
                                  prob: '1/5',
                                  rolls: 1,
                                  entries: [{ name: '', weight: 10, count: 1, minCount: 1, maxCount: 1 }],
                                },
                              ],
                            }
                          : p,
                      )
                    }
                  >
                    添加掉落池
                  </Button>
                </div>

                <Space direction="vertical" size={12} style={{ width: '100%' }}>
                  {current.pools.map((pool, pIdx) => (
                    <Card
                      key={pIdx}
                      size="small"
                      type="inner"
                      title={
                        <Space wrap>
                          <Input
                            size="small"
                            style={{ width: 160 }}
                            placeholder="池名称"
                            value={pool.name || ''}
                            onChange={(e) => {
                              setCurrent((prev) => {
                                if (!prev) return prev;
                                const pools = [...prev.pools];
                                pools[pIdx] = { ...pools[pIdx], name: e.target.value };
                                return { ...prev, pools };
                              });
                            }}
                          />
                          <Input
                            size="small"
                            addonBefore="概率"
                            style={{ width: 120 }}
                            value={pool.prob}
                            onChange={(e) => {
                              setCurrent((prev) => {
                                if (!prev) return prev;
                                const pools = [...prev.pools];
                                pools[pIdx] = { ...pools[pIdx], prob: e.target.value };
                                return { ...prev, pools };
                              });
                            }}
                          />
                          <InputNumber
                            size="small"
                            addonBefore="抽"
                            min={1}
                            style={{ width: 92 }}
                            value={pool.rolls || 1}
                            onChange={(v) => {
                              setCurrent((prev) => {
                                if (!prev) return prev;
                                const pools = [...prev.pools];
                                pools[pIdx] = { ...pools[pIdx], rolls: v || 1 };
                                return { ...prev, pools };
                              });
                            }}
                          />
                          <Select
                            size="small"
                            style={{ width: 112 }}
                            value={pool.scaleWithRate === true ? 'true' : pool.scaleWithRate === false ? 'false' : ''}
                            options={[
                              { value: '', label: '默认不吃倍率' },
                              { value: 'true', label: '吃全局倍率' },
                              { value: 'false', label: '不吃倍率' },
                            ]}
                            onChange={(v) => {
                              setCurrent((prev) => {
                                if (!prev) return prev;
                                const pools = [...prev.pools];
                                pools[pIdx] = {
                                  ...pools[pIdx],
                                  scaleWithRate: v === 'true' ? true : v === 'false' ? false : undefined,
                                };
                                return { ...prev, pools };
                              });
                            }}
                          />
                          <Checkbox
                            checked={!!pool.broadcast}
                            onChange={(e) => {
                              setCurrent((prev) => {
                                if (!prev) return prev;
                                const pools = [...prev.pools];
                                pools[pIdx] = { ...pools[pIdx], broadcast: e.target.checked };
                                return { ...prev, pools };
                              });
                            }}
                          >
                            整池播报
                          </Checkbox>
                        </Space>
                      }
                      extra={
                        <Button
                          size="small"
                          danger
                          type="text"
                          icon={<DeleteOutlined />}
                          onClick={() => {
                            setCurrent((prev) =>
                              prev ? { ...prev, pools: prev.pools.filter((_, i) => i !== pIdx) } : prev,
                            );
                          }}
                        />
                      }
                    >
                      <Table
                        rowKey={(_, idx) => String(idx)}
                        size="small"
                        pagination={false}
                        dataSource={pool.entries || []}
                        columns={[
                          {
                            title: '候选物品',
                            render: (_, ent, eIdx) => (
                              <AutoComplete
                                size="small"
                                style={{ width: '100%' }}
                                value={ent.name}
                                options={itemOptions}
                                filterOption={(input, opt) =>
                                  opt?.value?.toLowerCase().includes(input.trim().toLowerCase()) ?? false
                                }
                                onChange={(v) => {
                                  setCurrent((prev) => {
                                    if (!prev) return prev;
                                    const pools = [...prev.pools];
                                    const entries = [...pools[pIdx].entries];
                                    entries[eIdx] = { ...entries[eIdx], name: v };
                                    pools[pIdx] = { ...pools[pIdx], entries };
                                    return { ...prev, pools };
                                  });
                                }}
                              />
                            ),
                          },
                          {
                            title: '权重',
                            width: 84,
                            render: (_, ent, eIdx) => (
                              <InputNumber
                                size="small"
                                min={1}
                                style={{ width: 68 }}
                                value={ent.weight || 1}
                                onChange={(v) => {
                                  setCurrent((prev) => {
                                    if (!prev) return prev;
                                    const pools = [...prev.pools];
                                    const entries = [...pools[pIdx].entries];
                                    entries[eIdx] = { ...entries[eIdx], weight: v || 1 };
                                    pools[pIdx] = { ...pools[pIdx], entries };
                                    return { ...prev, pools };
                                  });
                                }}
                              />
                            ),
                          },
                          {
                            title: '最小',
                            width: 78,
                            render: (_, ent, eIdx) => (
                              <InputNumber
                                size="small"
                                min={1}
                                style={{ width: 64 }}
                                value={ent.minCount || ent.count || 1}
                                onChange={(v) => {
                                  const min = v || 1;
                                  setCurrent((prev) => {
                                    if (!prev) return prev;
                                    const pools = [...prev.pools];
                                    const entries = [...pools[pIdx].entries];
                                    const max = Math.max(min, entries[eIdx].maxCount || entries[eIdx].count || min);
                                    entries[eIdx] = { ...entries[eIdx], minCount: min, maxCount: max, count: max };
                                    pools[pIdx] = { ...pools[pIdx], entries };
                                    return { ...prev, pools };
                                  });
                                }}
                              />
                            ),
                          },
                          {
                            title: '最大',
                            width: 78,
                            render: (_, ent, eIdx) => (
                              <InputNumber
                                size="small"
                                min={1}
                                style={{ width: 64 }}
                                value={ent.maxCount || ent.count || 1}
                                onChange={(v) => {
                                  const max = v || 1;
                                  setCurrent((prev) => {
                                    if (!prev) return prev;
                                    const pools = [...prev.pools];
                                    const entries = [...pools[pIdx].entries];
                                    entries[eIdx] = { ...entries[eIdx], maxCount: max, count: max };
                                    pools[pIdx] = { ...pools[pIdx], entries };
                                    return { ...prev, pools };
                                  });
                                }}
                              />
                            ),
                          },
                          {
                            title: '播报',
                            width: 56,
                            render: (_, ent, eIdx) => (
                              <Checkbox
                                checked={!!ent.broadcast}
                                onChange={(e) => {
                                  setCurrent((prev) => {
                                    if (!prev) return prev;
                                    const pools = [...prev.pools];
                                    const entries = [...pools[pIdx].entries];
                                    entries[eIdx] = { ...entries[eIdx], broadcast: e.target.checked };
                                    pools[pIdx] = { ...pools[pIdx], entries };
                                    return { ...prev, pools };
                                  });
                                }}
                              />
                            ),
                          },
                          {
                            title: '',
                            width: 44,
                            render: (_, __, eIdx) => (
                              <Button
                                size="small"
                                type="text"
                                danger
                                icon={<DeleteOutlined />}
                                onClick={() => {
                                  setCurrent((prev) => {
                                    if (!prev) return prev;
                                    const pools = [...prev.pools];
                                    pools[pIdx] = {
                                      ...pools[pIdx],
                                      entries: pools[pIdx].entries.filter((_, i) => i !== eIdx),
                                    };
                                    return { ...prev, pools };
                                  });
                                }}
                              />
                            ),
                          },
                        ]}
                      />
                      <Button
                        size="small"
                        style={{ marginTop: 8 }}
                        icon={<PlusOutlined />}
                        onClick={() => {
                          setCurrent((prev) => {
                            if (!prev) return prev;
                            const pools = [...prev.pools];
                            pools[pIdx] = {
                              ...pools[pIdx],
                              entries: [
                                ...pools[pIdx].entries,
                                { name: '', weight: 10, count: 1, minCount: 1, maxCount: 1 },
                              ],
                            };
                            return { ...prev, pools };
                          });
                        }}
                      >
                        添加候选项
                      </Button>
                    </Card>
                  ))}
                </Space>
              </div>
            </Space>
          )}
        </Card>
      </div>
    </div>
  );
};
