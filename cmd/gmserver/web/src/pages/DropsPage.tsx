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
import { DeleteOutlined, PlusOutlined, ReloadOutlined, SaveOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type {
  DropItem,
  DropPool,
  DropSummary,
  LootBonusConfig,
  LootBonusSkillInfo,
} from '../api/types';
import { PageHeader } from '../components/PageHeader';
import { useUnsavedGuard } from '../hooks/useUnsavedGuard';
import { filterAutoOption, notifySaveResult } from '../utils/saveFeedback';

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
const JOB_COLORS = ['volcano', 'blue', 'green'];

export const DropsPage: React.FC = () => {
  const { message, modal } = App.useApp();
  const [tables, setTables] = useState<DropSummary[]>([]);
  const [monsters, setMonsters] = useState<string[]>([]);
  const [itemsCatalog, setItemsCatalog] = useState<string[]>([]);
  const [search, setSearch] = useState('');
  const [current, setCurrent] = useState<EditingDrop | null>(null);
  const [dropDirty, setDropDirty] = useState(false);
  const [bonusDirty, setBonusDirty] = useState(false);
  const [savingBonus, setSavingBonus] = useState(false);
  const [savingDrop, setSavingDrop] = useState(false);
  const [loading, setLoading] = useState(false);

  // 小极品状态
  const [maxLootStat, setMaxLootStat] = useState(100);
  const [skillJobFilter, setSkillJobFilter] = useState<string>('');
  const [skillSearch, setSkillSearch] = useState('');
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
    setLoading(true);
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
      setBonusDirty(false);
    } catch (err) {
      message.error(`加载爆率列表失败：${(err as Error).message}`);
    } finally {
      setLoading(false);
    }
  }, [message]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const mutateCurrent = (updater: (prev: EditingDrop) => EditingDrop) => {
    setCurrent((prev) => (prev ? updater(prev) : prev));
    setDropDirty(true);
  };

  const openFileRaw = async (file: string) => {
    try {
      const data = await gmApi.getDropFile(file);
      setCurrent({
        file: data.file,
        isNew: false,
        monster: data.monster,
        items: data.items || [],
        pools: data.pools || [],
      });
      setDropDirty(false);
    } catch (err) {
      message.error(`打开爆率文件失败：${(err as Error).message}`);
    }
  };

  const openFile = (file: string) => {
    if (!dropDirty) {
      void openFileRaw(file);
      return;
    }
    modal.confirm({
      title: '切换爆率文件？',
      content: '当前爆率表有未保存修改，切换将丢弃这些更改。',
      okText: '放弃并切换',
      okButtonProps: { danger: true },
      onOk: () => openFileRaw(file),
    });
  };

  const handleSaveDrop = useCallback(async () => {
    if (!current) return;
    setSavingDrop(true);
    try {
      const res = await gmApi.saveDropFile({
        file: current.file.trim(),
        monster: current.monster.trim(),
        items: current.items,
        pools: current.pools,
      });
      setCurrent((prev) => (prev ? { ...prev, file: res.data.file, isNew: false } : prev));
      setDropDirty(false);
      await loadAll();
      notifySaveResult(message, res.data, '爆率已保存并热生效！', '爆率已保存（待开服读取）。');
    } catch (err) {
      message.error(`保存失败：${(err as Error).message}`);
    } finally {
      setSavingDrop(false);
    }
  }, [current, loadAll, message]);

  useUnsavedGuard(dropDirty || bonusDirty, () => {
    if (dropDirty && current) void handleSaveDrop();
  });

  const handleDeleteDrop = async () => {
    if (!current || current.isNew) return;
    setSavingDrop(true);
    try {
      const res = await gmApi.deleteDropFile(current.file);
      setCurrent(null);
      setDropDirty(false);
      await loadAll();
      message.success(res.applied ? '已删除并热重载爆率表。' : '已删除爆率文件。');
    } catch (err) {
      message.error(`删除失败：${(err as Error).message}`);
    } finally {
      setSavingDrop(false);
    }
  };

  const handleSaveBonus = async () => {
    if ((bonus.minStat ?? 0) > (bonus.maxStat ?? 0)) {
      message.warning('小极品属性下限不能大于上限');
      return;
    }
    setSavingBonus(true);
    try {
      const skills = skillStates
        .filter((s) => s.enabled)
        .map((s) => ({ id: s.id, name: s.name, weight: Math.max(1, s.weight || 1), enabled: true }));
      const payload: LootBonusConfig = { ...bonus, skills };
      if (payload.chance == null) delete payload.chance;
      const res = await gmApi.saveLootBonus(payload);
      setBonusDirty(false);
      notifySaveResult(message, res.data, '小极品规则已保存并热生效！', '小极品规则已保存（待开服读取）。');
    } catch (err) {
      message.error(`保存小极品失败：${(err as Error).message}`);
    } finally {
      setSavingBonus(false);
    }
  };

  const filteredTables = useMemo(() => {
    const q = search.trim().toLowerCase();
    return tables.filter(
      (t) => t.monster.toLowerCase().includes(q) || t.file.toLowerCase().includes(q),
    );
  }, [tables, search]);

  const filteredSkills = useMemo(() => {
    const q = skillSearch.trim().toLowerCase();
    return skillStates
      .map((s, idx) => ({ ...s, _idx: idx }))
      .filter((s) => {
        if (skillJobFilter !== '' && String(s.job) !== skillJobFilter) return false;
        if (q && !s.name.toLowerCase().includes(q)) return false;
        return true;
      });
  }, [skillStates, skillJobFilter, skillSearch]);

  const itemOptions = useMemo(() => itemsCatalog.map((v) => ({ value: v })), [itemsCatalog]);
  const monsterOptions = useMemo(() => monsters.map((v) => ({ value: v })), [monsters]);

  const itemColumns: ColumnsType<DropItem> = [
    {
      title: '概率',
      dataIndex: 'prob',
      width: 100,
      render: (val, _, idx) => (
        <Input
          size="small"
          className="tabular-nums"
          placeholder="1/10"
          value={val}
          onChange={(e) =>
            mutateCurrent((prev) => {
              const items = [...prev.items];
              items[idx] = { ...items[idx], prob: e.target.value };
              return { ...prev, items };
            })
          }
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
          popupMatchSelectWidth={false}
          value={val}
          options={itemOptions}
          filterOption={filterAutoOption}
          onChange={(v) =>
            mutateCurrent((prev) => {
              const items = [...prev.items];
              items[idx] = { ...items[idx], name: v };
              return { ...prev, items };
            })
          }
        />
      ),
    },
    {
      title: '最小数',
      width: 82,
      render: (_, row, idx) => (
        <InputNumber
          size="small"
          min={1}
          className="tabular-nums"
          style={{ width: 68 }}
          value={row.minCount || row.count || 1}
          onChange={(v) => {
            const min = v || 1;
            mutateCurrent((prev) => {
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
      width: 82,
      render: (_, row, idx) => (
        <InputNumber
          size="small"
          min={1}
          className="tabular-nums"
          style={{ width: 68 }}
          value={row.maxCount || row.count || 1}
          onChange={(v) => {
            const max = v || 1;
            mutateCurrent((prev) => {
              const items = [...prev.items];
              const min = Math.min(max, items[idx].minCount || items[idx].count || max);
              items[idx] = { ...items[idx], minCount: min, maxCount: max, count: max };
              return { ...prev, items };
            });
          }}
        />
      ),
    },
    {
      title: '全局倍率',
      width: 148,
      render: (_, row, idx) => (
        <Select
          size="small"
          style={{ width: 132 }}
          popupMatchSelectWidth={false}
          value={row.scaleWithRate === true ? 'true' : row.scaleWithRate === false ? 'false' : ''}
          options={[
            { value: '', label: '默认(仅装备)' },
            { value: 'true', label: '强制吃倍率' },
            { value: 'false', label: '不吃倍率' },
          ]}
          onChange={(v) =>
            mutateCurrent((prev) => {
              const items = [...prev.items];
              items[idx] = {
                ...items[idx],
                scaleWithRate: v === 'true' ? true : v === 'false' ? false : undefined,
              };
              return { ...prev, items };
            })
          }
        />
      ),
    },
    {
      title: '播报',
      width: 56,
      align: 'center',
      render: (_, row, idx) => (
        <Checkbox
          checked={!!row.broadcast}
          onChange={(e) =>
            mutateCurrent((prev) => {
              const items = [...prev.items];
              items[idx] = { ...items[idx], broadcast: e.target.checked };
              return { ...prev, items };
            })
          }
        />
      ),
    },
    {
      title: '',
      width: 44,
      align: 'center',
      render: (_, __, idx) => (
        <Button
          size="small"
          type="text"
          danger
          icon={<DeleteOutlined />}
          onClick={() =>
            mutateCurrent((prev) => ({
              ...prev,
              items: prev.items.filter((_, i) => i !== idx),
            }))
          }
        />
      ),
    },
  ];

  const updateBonus = (patch: Partial<LootBonusConfig>) => {
    setBonus((b) => ({ ...b, ...patch }));
    setBonusDirty(true);
  };

  return (
    <div>
      <PageHeader
        title="爆率与小极品配置"
        description="编辑全局小极品规则（gameplay/loot_bonus.jsonc）以及各怪物爆率表与权重掉落池（mon_items/*.jsonc）。"
        dirty={dropDirty || bonusDirty}
        extra={
          <Button icon={<ReloadOutlined />} loading={loading} onClick={() => void loadAll()}>
            刷新列表
          </Button>
        }
      />

      <Card
        size="small"
        className="gm-card"
        title={
          <Space size={8}>
            <span>全局小极品规则</span>
            {bonusDirty && (
              <Tag color="processing" style={{ margin: 0 }}>
                未保存
              </Tag>
            )}
          </Space>
        }
        style={{ marginBottom: 16 }}
        extra={
          <Button
            type="primary"
            size="small"
            icon={<SaveOutlined />}
            loading={savingBonus}
            onClick={() => void handleSaveBonus()}
          >
            保存小极品配置
          </Button>
        }
      >
        <Space wrap size={[16, 10]} align="center">
          <Space size={6}>
            <Switch checked={bonus.enabled !== false} onChange={(v) => updateBonus({ enabled: v })} />
            <span style={{ fontWeight: 500 }}>启用小极品</span>
          </Space>
          <Space size={6}>
            <Typography.Text type="secondary" style={{ fontSize: 12.5 }}>
              触发分母 1/
            </Typography.Text>
            <InputNumber
              size="small"
              min={0}
              precision={0}
              placeholder="默认"
              className="tabular-nums"
              style={{ width: 84 }}
              value={bonus.chance ?? null}
              onChange={(v) => updateBonus({ chance: v ?? undefined })}
            />
          </Space>
          <Space size={6}>
            <Typography.Text type="secondary" style={{ fontSize: 12.5 }}>
              技能权重
            </Typography.Text>
            <InputNumber
              size="small"
              min={0}
              className="tabular-nums"
              style={{ width: 68 }}
              value={bonus.skillWeight}
              onChange={(v) => updateBonus({ skillWeight: v ?? 0 })}
            />
          </Space>
          <Space size={6}>
            <Typography.Text type="secondary" style={{ fontSize: 12.5 }}>
              属性权重
            </Typography.Text>
            <InputNumber
              size="small"
              min={0}
              className="tabular-nums"
              style={{ width: 68 }}
              value={bonus.statWeight}
              onChange={(v) => updateBonus({ statWeight: v ?? 0 })}
            />
          </Space>
          <Space size={6}>
            <Typography.Text type="secondary" style={{ fontSize: 12.5 }}>
              属性范围
            </Typography.Text>
            <InputNumber
              size="small"
              min={0}
              max={maxLootStat}
              className="tabular-nums"
              style={{ width: 64 }}
              value={bonus.minStat}
              onChange={(v) => updateBonus({ minStat: v ?? 0 })}
            />
            <span>~</span>
            <InputNumber
              size="small"
              min={0}
              max={maxLootStat}
              className="tabular-nums"
              style={{ width: 64 }}
              value={bonus.maxStat}
              onChange={(v) => updateBonus({ maxStat: v ?? 0 })}
            />
          </Space>
          <Space size={10}>
            <Checkbox checked={bonus.allowDC !== false} onChange={(e) => updateBonus({ allowDC: e.target.checked })}>
              攻击
            </Checkbox>
            <Checkbox checked={bonus.allowMC !== false} onChange={(e) => updateBonus({ allowMC: e.target.checked })}>
              魔法
            </Checkbox>
            <Checkbox checked={bonus.allowSC !== false} onChange={(e) => updateBonus({ allowSC: e.target.checked })}>
              道术
            </Checkbox>
          </Space>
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
                  <div className="toolbar-row" style={{ marginBottom: 10 }}>
                    <Space wrap size={8}>
                      <Select
                        size="small"
                        style={{ width: 110 }}
                        value={skillJobFilter}
                        onChange={setSkillJobFilter}
                        options={[
                          { value: '', label: '全部职业' },
                          { value: '0', label: '战士' },
                          { value: '1', label: '法师' },
                          { value: '2', label: '道士' },
                        ]}
                      />
                      <Input.Search
                        size="small"
                        allowClear
                        placeholder="搜索技能名"
                        style={{ width: 160 }}
                        value={skillSearch}
                        onChange={(e) => setSkillSearch(e.target.value)}
                      />
                    </Space>
                    <Space size={6}>
                      <Button
                        size="small"
                        onClick={() => {
                          setSkillStates((prev) => prev.map((s, i) => ({ ...s, enabled: i < 5 })));
                          setBonusDirty(true);
                        }}
                      >
                        经典 5 技能
                      </Button>
                      <Button
                        size="small"
                        onClick={() => {
                          setSkillStates((prev) => prev.map((s) => ({ ...s, enabled: true })));
                          setBonusDirty(true);
                        }}
                      >
                        全选
                      </Button>
                      <Button
                        size="small"
                        onClick={() => {
                          setSkillStates((prev) => prev.map((s) => ({ ...s, enabled: false })));
                          setBonusDirty(true);
                        }}
                      >
                        清空
                      </Button>
                    </Space>
                  </div>
                  <Row gutter={[8, 8]}>
                    {filteredSkills.map((s) => (
                      <Col xs={24} sm={12} md={8} lg={6} key={s.id}>
                        <div className={`skill-pool-item${s.enabled ? ' enabled' : ''}`}>
                          <Checkbox
                            checked={s.enabled}
                            onChange={(e) => {
                              setSkillStates((prev) => {
                                const next = [...prev];
                                next[s._idx] = { ...next[s._idx], enabled: e.target.checked };
                                return next;
                              });
                              setBonusDirty(true);
                            }}
                          >
                            <Tag
                              color={JOB_COLORS[s.job] ?? 'default'}
                              style={{ marginInlineEnd: 5, fontSize: 11, lineHeight: '16px' }}
                            >
                              {JOB_NAMES[s.job] ?? s.job}
                            </Tag>
                            <span>{s.name}</span>
                          </Checkbox>
                          <InputNumber
                            size="small"
                            min={1}
                            title="抽取权重"
                            style={{ width: 54 }}
                            value={s.weight}
                            onChange={(v) => {
                              setSkillStates((prev) => {
                                const next = [...prev];
                                next[s._idx] = { ...next[s._idx], weight: v ?? 1 };
                                return next;
                              });
                              setBonusDirty(true);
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
          className="gm-card"
          title={`爆率文件 (${filteredTables.length})`}
          extra={
            <Button
              size="small"
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => {
                const startNew = () => {
                  setCurrent({
                    file: '',
                    isNew: true,
                    monster: '',
                    items: [{ prob: '1/10', name: '金币', count: 100, minCount: 100, maxCount: 100 }],
                    pools: [],
                  });
                  setDropDirty(true);
                };
                if (!dropDirty) return startNew();
                modal.confirm({
                  title: '新建爆率表？',
                  content: '当前爆率表有未保存修改，新建将丢弃这些更改。',
                  okText: '继续新建',
                  okButtonProps: { danger: true },
                  onOk: startNew,
                });
              }}
            >
              新建
            </Button>
          }
        >
          <Input.Search
            allowClear
            placeholder="搜索怪物或文件名"
            style={{ marginBottom: 10 }}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <div className="editor-list-scroll">
            {filteredTables.length === 0 ? (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无匹配爆率文件" style={{ padding: '24px 0' }} />
            ) : (
              filteredTables.map((t) => (
                <button
                  key={t.file}
                  type="button"
                  className={`editor-list-item${current && !current.isNew && current.file === t.file ? ' active' : ''}`}
                  onClick={() => openFile(t.file)}
                >
                  <span className="editor-list-item-title">{t.monster || t.file}</span>
                  <Typography.Text type="secondary" className="tabular-nums" style={{ fontSize: 12, flexShrink: 0 }}>
                    {t.itemCount}项{t.poolCount ? ` · ${t.poolCount}池` : ''}
                  </Typography.Text>
                </button>
              ))
            )}
          </div>
        </Card>

        <Card
          size="small"
          className="gm-card"
          title={
            current ? (
              <Space size={8}>
                <span>{current.isNew ? '新建怪物爆率表' : `编辑爆率：${current.monster} (${current.file})`}</span>
                {dropDirty && (
                  <Tag color="processing" style={{ margin: 0 }}>
                    未保存
                  </Tag>
                )}
              </Space>
            ) : (
              '爆率编辑器'
            )
          }
          extra={
            current && (
              <Space>
                {!current.isNew && (
                  <Popconfirm title={`确定删除 ${current.file} 吗？`} onConfirm={handleDeleteDrop}>
                    <Button size="small" danger icon={<DeleteOutlined />} disabled={savingDrop}>
                      删除
                    </Button>
                  </Popconfirm>
                )}
                <Button
                  size="small"
                  type="primary"
                  icon={<SaveOutlined />}
                  loading={savingDrop}
                  onClick={() => void handleSaveDrop()}
                >
                  保存并热重载
                </Button>
              </Space>
            )
          }
        >
          {!current ? (
            <Empty description="请在左侧选择怪物爆率表，或点击「新建」" style={{ padding: '48px 0' }} />
          ) : (
            <Space direction="vertical" size={16} style={{ width: '100%' }}>
              <Row gutter={12}>
                <Col xs={24} sm={12}>
                  <span className="field-label">怪物名称（* 表示默认兜底）</span>
                  <AutoComplete
                    style={{ width: '100%' }}
                    popupMatchSelectWidth={false}
                    value={current.monster}
                    options={monsterOptions}
                    placeholder="例如 白野猪"
                    filterOption={filterAutoOption}
                    onChange={(v) => mutateCurrent((p) => ({ ...p, monster: v }))}
                  />
                </Col>
                <Col xs={24} sm={12}>
                  <span className="field-label">文件名（留空自动按怪物名生成）</span>
                  <Input
                    readOnly={!current.isNew}
                    value={current.file}
                    placeholder="例如 白野猪.jsonc"
                    onChange={(e) => mutateCurrent((p) => ({ ...p, file: e.target.value }))}
                  />
                </Col>
              </Row>

              <div>
                <div className="field-section-title">
                  <span>常规掉落项 ({current.items.length})</span>
                  <Button
                    size="small"
                    icon={<PlusOutlined />}
                    onClick={() =>
                      mutateCurrent((p) => ({
                        ...p,
                        items: [...p.items, { prob: '1/10', name: '', count: 1, minCount: 1, maxCount: 1 }],
                      }))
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
                  scroll={{ x: 660 }}
                />
              </div>

              <div>
                <div className="field-section-title">
                  <span>权重掉落池（pools · {current.pools.length}）</span>
                  <Button
                    size="small"
                    icon={<PlusOutlined />}
                    onClick={() =>
                      mutateCurrent((p) => ({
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
                      }))
                    }
                  >
                    添加掉落池
                  </Button>
                </div>

                {current.pools.length === 0 ? (
                  <div className="subtle-panel" style={{ textAlign: 'center', color: '#64748b', fontSize: 13 }}>
                    暂未配置权重掉落池，点击右上角「添加掉落池」可创建多选一随机奖励池。
                  </div>
                ) : (
                  <Space direction="vertical" size={12} style={{ width: '100%' }}>
                    {current.pools.map((pool, pIdx) => (
                      <div
                        key={pIdx}
                        style={{
                          border: '1px solid #e5eaf2',
                          borderRadius: 8,
                          overflow: 'hidden',
                          background: '#ffffff',
                        }}
                      >
                        <div className="pool-toolbar">
                          <Space wrap size={8}>
                            <Input
                              size="small"
                              style={{ width: 150 }}
                              placeholder="池名称"
                              value={pool.name || ''}
                              onChange={(e) =>
                                mutateCurrent((prev) => {
                                  const pools = [...prev.pools];
                                  pools[pIdx] = { ...pools[pIdx], name: e.target.value };
                                  return { ...prev, pools };
                                })
                              }
                            />
                            <Space.Compact size="small">
                              <span className="inline-field-label">概率</span>
                              <Input
                                size="small"
                                className="tabular-nums"
                                style={{ width: 76 }}
                                value={pool.prob}
                                onChange={(e) =>
                                  mutateCurrent((prev) => {
                                    const pools = [...prev.pools];
                                    pools[pIdx] = { ...pools[pIdx], prob: e.target.value };
                                    return { ...prev, pools };
                                  })
                                }
                              />
                            </Space.Compact>
                            <Space.Compact size="small">
                              <span className="inline-field-label">抽次</span>
                              <InputNumber
                                size="small"
                                min={1}
                                className="tabular-nums"
                                style={{ width: 58 }}
                                value={pool.rolls || 1}
                                onChange={(v) =>
                                  mutateCurrent((prev) => {
                                    const pools = [...prev.pools];
                                    pools[pIdx] = { ...pools[pIdx], rolls: v || 1 };
                                    return { ...prev, pools };
                                  })
                                }
                              />
                            </Space.Compact>
                            <Select
                              size="small"
                              style={{ width: 132 }}
                              popupMatchSelectWidth={false}
                              value={pool.scaleWithRate === true ? 'true' : pool.scaleWithRate === false ? 'false' : ''}
                              options={[
                                { value: '', label: '默认不吃倍率' },
                                { value: 'true', label: '吃全局倍率' },
                                { value: 'false', label: '不吃倍率' },
                              ]}
                              onChange={(v) =>
                                mutateCurrent((prev) => {
                                  const pools = [...prev.pools];
                                  pools[pIdx] = {
                                    ...pools[pIdx],
                                    scaleWithRate: v === 'true' ? true : v === 'false' ? false : undefined,
                                  };
                                  return { ...prev, pools };
                                })
                              }
                            />
                            <Checkbox
                              checked={!!pool.broadcast}
                              onChange={(e) =>
                                mutateCurrent((prev) => {
                                  const pools = [...prev.pools];
                                  pools[pIdx] = { ...pools[pIdx], broadcast: e.target.checked };
                                  return { ...prev, pools };
                                })
                              }
                            >
                              整池播报
                            </Checkbox>
                          </Space>

                          <Popconfirm
                            title={`删除掉落池「${pool.name || `#${pIdx + 1}`}」？`}
                            onConfirm={() =>
                              mutateCurrent((prev) => ({
                                ...prev,
                                pools: prev.pools.filter((_, i) => i !== pIdx),
                              }))
                            }
                          >
                            <Button size="small" danger type="text" icon={<DeleteOutlined />} />
                          </Popconfirm>
                        </div>

                        <div style={{ padding: 10 }}>
                          <Table
                            rowKey={(_, idx) => String(idx)}
                            size="small"
                            className="compact-table"
                            pagination={false}
                            dataSource={pool.entries || []}
                            columns={[
                              {
                                title: '候选物品',
                                render: (_, ent, eIdx) => (
                                  <AutoComplete
                                    size="small"
                                    style={{ width: '100%' }}
                                    popupMatchSelectWidth={false}
                                    value={ent.name}
                                    options={itemOptions}
                                    filterOption={filterAutoOption}
                                    onChange={(v) =>
                                      mutateCurrent((prev) => {
                                        const pools = [...prev.pools];
                                        const entries = [...pools[pIdx].entries];
                                        entries[eIdx] = { ...entries[eIdx], name: v };
                                        pools[pIdx] = { ...pools[pIdx], entries };
                                        return { ...prev, pools };
                                      })
                                    }
                                  />
                                ),
                              },
                              {
                                title: '权重',
                                width: 80,
                                render: (_, ent, eIdx) => (
                                  <InputNumber
                                    size="small"
                                    min={1}
                                    className="tabular-nums"
                                    style={{ width: 64 }}
                                    value={ent.weight || 1}
                                    onChange={(v) =>
                                      mutateCurrent((prev) => {
                                        const pools = [...prev.pools];
                                        const entries = [...pools[pIdx].entries];
                                        entries[eIdx] = { ...entries[eIdx], weight: v || 1 };
                                        pools[pIdx] = { ...pools[pIdx], entries };
                                        return { ...prev, pools };
                                      })
                                    }
                                  />
                                ),
                              },
                              {
                                title: '最小',
                                width: 76,
                                render: (_, ent, eIdx) => (
                                  <InputNumber
                                    size="small"
                                    min={1}
                                    className="tabular-nums"
                                    style={{ width: 62 }}
                                    value={ent.minCount || ent.count || 1}
                                    onChange={(v) => {
                                      const min = v || 1;
                                      mutateCurrent((prev) => {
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
                                width: 76,
                                render: (_, ent, eIdx) => (
                                  <InputNumber
                                    size="small"
                                    min={1}
                                    className="tabular-nums"
                                    style={{ width: 62 }}
                                    value={ent.maxCount || ent.count || 1}
                                    onChange={(v) => {
                                      const max = v || 1;
                                      mutateCurrent((prev) => {
                                        const pools = [...prev.pools];
                                        const entries = [...pools[pIdx].entries];
                                        const min = Math.min(max, entries[eIdx].minCount || entries[eIdx].count || max);
                                        entries[eIdx] = { ...entries[eIdx], minCount: min, maxCount: max, count: max };
                                        pools[pIdx] = { ...pools[pIdx], entries };
                                        return { ...prev, pools };
                                      });
                                    }}
                                  />
                                ),
                              },
                              {
                                title: '播报',
                                width: 52,
                                align: 'center',
                                render: (_, ent, eIdx) => (
                                  <Checkbox
                                    checked={!!ent.broadcast}
                                    onChange={(e) =>
                                      mutateCurrent((prev) => {
                                        const pools = [...prev.pools];
                                        const entries = [...pools[pIdx].entries];
                                        entries[eIdx] = { ...entries[eIdx], broadcast: e.target.checked };
                                        pools[pIdx] = { ...pools[pIdx], entries };
                                        return { ...prev, pools };
                                      })
                                    }
                                  />
                                ),
                              },
                              {
                                title: '',
                                width: 42,
                                align: 'center',
                                render: (_, __, eIdx) => (
                                  <Button
                                    size="small"
                                    type="text"
                                    danger
                                    icon={<DeleteOutlined />}
                                    onClick={() =>
                                      mutateCurrent((prev) => {
                                        const pools = [...prev.pools];
                                        pools[pIdx] = {
                                          ...pools[pIdx],
                                          entries: pools[pIdx].entries.filter((_, i) => i !== eIdx),
                                        };
                                        return { ...prev, pools };
                                      })
                                    }
                                  />
                                ),
                              },
                            ]}
                          />
                          <Button
                            size="small"
                            style={{ marginTop: 8 }}
                            icon={<PlusOutlined />}
                            onClick={() =>
                              mutateCurrent((prev) => {
                                const pools = [...prev.pools];
                                pools[pIdx] = {
                                  ...pools[pIdx],
                                  entries: [
                                    ...pools[pIdx].entries,
                                    { name: '', weight: 10, count: 1, minCount: 1, maxCount: 1 },
                                  ],
                                };
                                return { ...prev, pools };
                              })
                            }
                          >
                            添加候选项
                          </Button>
                        </div>
                      </div>
                    ))}
                  </Space>
                )}
              </div>
            </Space>
          )}
        </Card>
      </div>
    </div>
  );
};
