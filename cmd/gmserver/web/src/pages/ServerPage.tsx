import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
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
  Tabs,
} from 'antd';
import { DeleteOutlined, PlusOutlined, ReloadOutlined, SaveOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { AdminEntry } from '../api/types';
import { PageHeader } from '../components/PageHeader';
import { useUnsavedGuard } from '../hooks/useUnsavedGuard';
import { filterAutoOption, notifySaveResult } from '../utils/saveFeedback';

type FieldSpec = [string, string, string, 'text' | 'number' | 'map' | 'item'];

const BIRTH_SPEC: FieldSpec[] = [
  ['game', 'homeMap', '默认出生 / 回城地图', 'map'],
  ['game', 'homeX', '默认出生 X', 'number'],
  ['game', 'homeY', '默认出生 Y', 'number'],
  ['game', 'redHomeMap', '红名回城地图', 'map'],
  ['game', 'redHomeX', '红名回城 X', 'number'],
  ['game', 'redHomeY', '红名回城 Y', 'number'],
  ['player', 'startingGold', '新手初始金币', 'number'],
  ['player', 'maxBagSlots', '背包最大格数', 'number'],
  ['player', 'maxStorageSlots', '仓库最大格数', 'number'],
  ['player', 'maxGold', '角色金币上限', 'number'],
  ['player', 'maxSlaves', '最大召唤宝宝数量', 'number'],
  ['player', 'maxSlaveLevel', '宝宝最高等级', 'number'],
  ['player', 'hpRegenInterval', '自动回血间隔 (ms)', 'number'],
  ['player', 'mpRegenInterval', '自动回蓝间隔 (ms)', 'number'],
  ['player', 'autoReviveDelay', '死亡自动复活延迟 (ms)', 'number'],
  ['game', 'groupMembersMax', '队伍最大人数', 'number'],
];

const COMBAT_SPEC: FieldSpec[] = [
  ['economy', 'upgradeFee', '武器升级费用 (金币)', 'number'],
  ['economy', 'upgradeWaitTime', '武器升级等待时间 (ms)', 'number'],
  ['economy', 'upgradeMaxPoints', '武器升级最大点数', 'number'],
  ['economy', 'upgradeMaterial', '武器升级所需矿石', 'item'],
  ['economy', 'upgradeCurseChance', '武器升级碎刀/诅咒分母', 'number'],
  ['economy', 'guildCreateCost', '创建行会费用', 'number'],
  ['economy', 'castleTaxRate', '沙巴克默认税率 (%)', 'number'],
  ['drop', 'addValueChance', '小极品默认触发分母 (1/N)', 'number'],
  ['drop', 'equipDuraMin', '掉落装备最低持久 (%)', 'number'],
  ['player', 'dropEquipRate', '白名死亡爆装备分母', 'number'],
  ['player', 'dropEquipRateRed', '红名死亡爆装备分母', 'number'],
  ['player', 'dropBagRate', '死亡爆背包物品分母', 'number'],
  ['combat', 'fireHitCooldown', '烈火剑法冷却 (ms)', 'number'],
  ['combat', 'twinHitCooldown', '双烈火窗口 (ms)', 'number'],
  ['combat', 'magicShieldRatio', '魔法盾减伤比例 (%)', 'number'],
  ['combat', 'paralysisDenom', '麻痹触发分母 (1/N)', 'number'],
  ['combat', 'paralysisDuration', '麻痹持续时间 (ms)', 'number'],
  ['combat', 'pkProtectLevel', '新手 PK 保护等级', 'number'],
  ['pk', 'pointsPerKill', '恶意击杀增加 PK 值', 'number'],
  ['pk', 'decayInterval', 'PK 值衰减间隔 (ms)', 'number'],
];

interface ExpRow {
  _id: number;
  level: number;
  exp: number;
}

export const ServerPage: React.FC = () => {
  const { message, modal } = App.useApp();
  const nextExpId = useRef(1);
  const [serverData, setServerData] = useState<Record<string, Record<string, unknown>>>({});
  const [startingItems, setStartingItems] = useState<string[]>([]);
  const [mapNames, setMapNames] = useState<Record<string, string>>({});
  const [itemsCatalog, setItemsCatalog] = useState<string[]>([]);
  const [expMeta, setExpMeta] = useState({ highLevel: 1000, killMonExpMultiple: 1, baseExp: 100 });
  const [expRows, setExpRows] = useState<ExpRow[]>([]);
  const [expSearch, setExpSearch] = useState('');
  const [curveScale, setCurveScale] = useState(100);
  const [curveMaxLv, setCurveMaxLv] = useState(60);
  const [notice, setNotice] = useState('');
  const [wordFilter, setWordFilter] = useState('');
  const [admins, setAdmins] = useState<AdminEntry[]>([]);
  const [dirty, setDirty] = useState(false);
  const [applied, setApplied] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);

  const loadAll = useCallback(async () => {
    setBusy(true);
    try {
      const data = await gmApi.getServerConfig();
      const srv = data.server || {};
      setServerData(srv);
      setMapNames(data.mapNames || {});
      setItemsCatalog(data.items || []);
      const startArr = srv.player?.startingItems;
      setStartingItems(Array.isArray(startArr) ? startArr.map(String).filter(Boolean) : []);

      setExpMeta({
        highLevel: data.expTable?.highLevel ?? 1000,
        killMonExpMultiple: data.expTable?.killMonExpMultiple ?? 1,
        baseExp: data.expTable?.baseExp ?? 100,
      });

      const rows: ExpRow[] = [];
      for (const [k, v] of Object.entries(data.expTable?.levels || {})) {
        const lv = Number(k.replace(/^level/i, ''));
        if (lv > 0 && v > 0) {
          rows.push({ _id: nextExpId.current++, level: lv, exp: Number(v) });
        }
      }
      rows.sort((a, b) => a.level - b.level);
      setExpRows(rows);
      setNotice(data.notice || '');
      setWordFilter(data.wordFilter || '');
      setAdmins(data.admins || []);
      setDirty(false);
    } catch (err) {
      message.error(`加载配置失败：${(err as Error).message}`);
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

  const itemOptions = useMemo(
    () => itemsCatalog.map((v) => ({ value: v, label: v })),
    [itemsCatalog],
  );

  const setField = (sec: string, key: string, val: unknown) => {
    setServerData((prev) => {
      const next = { ...prev, [sec]: { ...(prev[sec] || {}) } };
      if (val === '' || val == null) {
        delete next[sec][key];
      } else {
        next[sec][key] = val;
      }
      return next;
    });
    setDirty(true);
  };

  const renderSpecGrid = (spec: FieldSpec[]) => (
    <Row gutter={[14, 14]}>
      {spec.map(([sec, key, label, type]) => {
        const val = serverData[sec]?.[key];
        return (
          <Col xs={24} sm={12} md={8} lg={6} key={`${sec}.${key}`}>
            <span className="field-label">{label}</span>
            {type === 'map' ? (
              <AutoComplete
                style={{ width: '100%' }}
                placeholder="默认"
                options={mapOptions}
                filterOption={filterAutoOption}
                popupMatchSelectWidth={false}
                value={val == null ? '' : String(val)}
                onChange={(v) => setField(sec, key, v.trim() || undefined)}
              />
            ) : type === 'item' ? (
              <AutoComplete
                style={{ width: '100%' }}
                placeholder="默认"
                options={itemOptions}
                filterOption={filterAutoOption}
                popupMatchSelectWidth={false}
                value={val == null ? '' : String(val)}
                onChange={(v) => setField(sec, key, v.trim() || undefined)}
              />
            ) : type === 'text' ? (
              <Input
                placeholder="默认"
                value={val == null ? '' : String(val)}
                onChange={(e) => setField(sec, key, e.target.value.trim() || undefined)}
              />
            ) : (
              <InputNumber
                placeholder="默认"
                style={{ width: '100%' }}
                className="tabular-nums"
                value={val == null ? null : Number(val)}
                onChange={(v) => setField(sec, key, v)}
              />
            )}
          </Col>
        );
      })}
    </Row>
  );

  const handleSave = useCallback(async () => {
    setBusy(true);
    try {
      const nextServer = {
        ...serverData,
        player: {
          ...(serverData.player || {}),
          startingItems: startingItems.map((s) => s.trim()).filter(Boolean),
        },
      };
      const levels: Record<string, number> = {};
      for (const r of expRows) {
        if (r.level > 0 && r.exp > 0) levels[`Level${r.level}`] = r.exp;
      }
      const res = await gmApi.saveServerConfig({
        server: nextServer,
        expTable: {
          highLevel: expMeta.highLevel,
          killMonExpMultiple: expMeta.killMonExpMultiple,
          baseExp: expMeta.baseExp,
          levels,
        },
        notice,
        wordFilter,
        admins,
      });
      setDirty(false);
      setApplied(res.data.applied);
      notifySaveResult(
        message,
        res.data,
        '全部核心参数、经验表与公告已热重载生效！',
        '已保存到磁盘（待开服读取）。',
      );
    } catch (err) {
      message.error(`保存失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  }, [serverData, startingItems, expRows, expMeta, notice, wordFilter, admins, message]);

  useUnsavedGuard(dirty, () => void handleSave());

  const filteredExpRows = useMemo(() => {
    const q = expSearch.trim();
    if (!q) return expRows;
    return expRows.filter((r) => String(r.level).includes(q) || String(r.exp).includes(q));
  }, [expRows, expSearch]);

  const updateExpRow = (id: number, patch: Partial<ExpRow>) => {
    setExpRows((prev) => prev.map((r) => (r._id === id ? { ...r, ...patch } : r)));
    setDirty(true);
  };

  const deleteExpRow = (id: number) => {
    setExpRows((prev) => prev.filter((r) => r._id !== id));
    setDirty(true);
  };

  return (
    <div>
      <PageHeader
        title="核心参数、经验表与公告"
        description="管理 server.jsonc 运行参数、exp_table.jsonc 升级经验曲线、登录公告、屏蔽词表与游戏内 GM 权限表。"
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
              保存全部配置并热重载
            </Button>
          </>
        }
      />

      <Card size="small" className="gm-card">
        <Tabs
          items={[
            {
              key: 'birth',
              label: '新手出生与角色上限',
              children: (
                <Space direction="vertical" size={16} style={{ width: '100%' }}>
                  {renderSpecGrid(BIRTH_SPEC)}
                  <div>
                    <span className="field-label">
                      新手建号赠送物品（支持选择物品库或直接回车新增）
                    </span>
                    <Select
                      mode="tags"
                      style={{ width: '100%' }}
                      placeholder="留空使用默认新手装，例如：乌木剑、布衣(男)、金创药(小量)"
                      value={startingItems}
                      options={itemOptions}
                      tokenSeparators={[',', '，']}
                      onChange={(vals) => {
                        setStartingItems(vals);
                        setDirty(true);
                      }}
                    />
                  </div>
                </Space>
              ),
            },
            {
              key: 'combat',
              label: '经济、战斗与 PK',
              children: renderSpecGrid(COMBAT_SPEC),
            },
            {
              key: 'exp',
              label: `升级经验表 (${expRows.length})`,
              children: (
                <Space direction="vertical" size={14} style={{ width: '100%' }}>
                  <div className="subtle-panel">
                    <Row gutter={[12, 12]}>
                      <Col xs={24} sm={8}>
                        <span className="field-label">高等级界限 (highLevel)</span>
                        <InputNumber
                          min={1}
                          style={{ width: '100%' }}
                          value={expMeta.highLevel}
                          onChange={(v) => {
                            setExpMeta((p) => ({ ...p, highLevel: v ?? 1000 }));
                            setDirty(true);
                          }}
                        />
                      </Col>
                      <Col xs={24} sm={8}>
                        <span className="field-label">杀怪经验全局系数 (killMonExpMultiple)</span>
                        <InputNumber
                          min={1}
                          style={{ width: '100%' }}
                          value={expMeta.killMonExpMultiple}
                          onChange={(v) => {
                            setExpMeta((p) => ({ ...p, killMonExpMultiple: v ?? 1 }));
                            setDirty(true);
                          }}
                        />
                      </Col>
                      <Col xs={24} sm={8}>
                        <span className="field-label">基础经验基数 (baseExp)</span>
                        <InputNumber
                          min={1}
                          style={{ width: '100%' }}
                          value={expMeta.baseExp}
                          onChange={(v) => {
                            setExpMeta((p) => ({ ...p, baseExp: v ?? 100 }));
                            setDirty(true);
                          }}
                        />
                      </Col>
                    </Row>
                  </div>

                  <div className="toolbar-row" style={{ marginBottom: 0 }}>
                    <Space wrap size={8}>
                      <Input.Search
                        allowClear
                        size="small"
                        placeholder="按等级搜索"
                        style={{ width: 150 }}
                        value={expSearch}
                        onChange={(e) => setExpSearch(e.target.value)}
                      />
                      <Space.Compact size="small">
                        <span className="inline-field-label">系数</span>
                        <InputNumber
                          size="small"
                          min={1}
                          style={{ width: 88 }}
                          value={curveScale}
                          onChange={(v) => setCurveScale(v ?? 100)}
                        />
                      </Space.Compact>
                      <Space.Compact size="small">
                        <span className="inline-field-label">最大级数</span>
                        <InputNumber
                          size="small"
                          min={1}
                          max={200}
                          style={{ width: 78 }}
                          value={curveMaxLv}
                          onChange={(v) => setCurveMaxLv(v ?? 60)}
                        />
                      </Space.Compact>
                      <Button
                        size="small"
                        onClick={() => {
                          const next: ExpRow[] = [];
                          for (let lv = 1; lv <= curveMaxLv; lv++) {
                            next.push({ _id: nextExpId.current++, level: lv, exp: lv * lv * curveScale });
                          }
                          setExpRows(next);
                          setDirty(true);
                          message.info(`已生成 1–${curveMaxLv} 级经验曲线，请点击顶部保存按钮生效。`);
                        }}
                      >
                        按 Lv²×系数 生成曲线
                      </Button>
                    </Space>

                    <Button
                      size="small"
                      type="primary"
                      icon={<PlusOutlined />}
                      onClick={() => {
                        const nextLv = expRows.reduce((m, r) => Math.max(m, r.level), 0) + 1;
                        setExpRows((p) => [
                          ...p,
                          { _id: nextExpId.current++, level: nextLv, exp: nextLv * nextLv * 100 },
                        ]);
                        setDirty(true);
                      }}
                    >
                      新增等级行
                    </Button>
                  </div>

                  <Table<ExpRow>
                    rowKey="_id"
                    size="small"
                    className="compact-table"
                    dataSource={filteredExpRows}
                    pagination={{
                      pageSize: 25,
                      showSizeChanger: true,
                      showTotal: (t) => `共 ${t} 条等级配置`,
                    }}
                    columns={[
                      {
                        title: '等级 (LevelN)',
                        width: 180,
                        render: (_, r) => (
                          <InputNumber
                            size="small"
                            min={1}
                            className="tabular-nums"
                            style={{ width: 120 }}
                            value={r.level}
                            onChange={(v) => updateExpRow(r._id, { level: v ?? 1 })}
                          />
                        ),
                      },
                      {
                        title: '升级所需经验',
                        render: (_, r) => (
                          <InputNumber
                            size="small"
                            min={1}
                            className="tabular-nums"
                            style={{ width: 220 }}
                            value={r.exp}
                            onChange={(v) => updateExpRow(r._id, { exp: v ?? 1 })}
                          />
                        ),
                      },
                      {
                        title: '操作',
                        width: 68,
                        align: 'center',
                        render: (_, r) => (
                          <Button
                            size="small"
                            type="text"
                            danger
                            icon={<DeleteOutlined />}
                            onClick={() => deleteExpRow(r._id)}
                          />
                        ),
                      },
                    ]}
                  />
                </Space>
              ),
            },
            {
              key: 'ops',
              label: '登录公告、屏蔽词与 GM 权限',
              children: (
                <Space direction="vertical" size={16} style={{ width: '100%' }}>
                  <Row gutter={[16, 16]}>
                    <Col xs={24} md={12}>
                      <span className="field-label" style={{ fontSize: 13 }}>
                        玩家登录公告（notice/notice.jsonc）
                      </span>
                      <Input.TextArea
                        rows={8}
                        placeholder="欢迎来到 MarfaGo！"
                        value={notice}
                        onChange={(e) => {
                          setNotice(e.target.value);
                          setDirty(true);
                        }}
                      />
                    </Col>
                    <Col xs={24} md={12}>
                      <span className="field-label" style={{ fontSize: 13 }}>
                        敏感词表（WordFilter.txt，每行一个）
                      </span>
                      <Input.TextArea
                        rows={8}
                        placeholder="每行输入一个敏感词"
                        value={wordFilter}
                        onChange={(e) => {
                          setWordFilter(e.target.value);
                          setDirty(true);
                        }}
                      />
                    </Col>
                  </Row>

                  <Card
                    size="small"
                    type="inner"
                    title={`游戏内 GM 权限表（guards/admin_list.jsonc · ${admins.length} 人）`}
                    extra={
                      <Button
                        size="small"
                        type="primary"
                        icon={<PlusOutlined />}
                        onClick={() => {
                          setAdmins((p) => [...p, { name: '', level: 10, ip: '*' }]);
                          setDirty(true);
                        }}
                      >
                        添加 GM 角色
                      </Button>
                    }
                  >
                    <Table<AdminEntry>
                      rowKey={(_, i) => String(i)}
                      size="small"
                      className="compact-table"
                      pagination={false}
                      dataSource={admins}
                      columns={[
                        {
                          title: '角色名称',
                          render: (_, a, idx) => (
                            <Input
                              size="small"
                              placeholder="输入角色名"
                              value={a.name}
                              onChange={(e) => {
                                setAdmins((p) => {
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
                          title: '权限等级 (1–10)',
                          width: 150,
                          render: (_, a, idx) => (
                            <InputNumber
                              size="small"
                              min={1}
                              max={10}
                              style={{ width: 100 }}
                              value={a.level}
                              onChange={(v) => {
                                setAdmins((p) => {
                                  const n = [...p];
                                  n[idx] = { ...n[idx], level: v ?? 10 };
                                  return n;
                                });
                                setDirty(true);
                              }}
                            />
                          ),
                        },
                        {
                          title: '允许 IP（* 不限）',
                          width: 200,
                          render: (_, a, idx) => (
                            <Input
                              size="small"
                              value={a.ip}
                              onChange={(e) => {
                                setAdmins((p) => {
                                  const n = [...p];
                                  n[idx] = { ...n[idx], ip: e.target.value };
                                  return n;
                                });
                                setDirty(true);
                              }}
                            />
                          ),
                        },
                        {
                          title: '操作',
                          width: 64,
                          align: 'center',
                          render: (_, a, idx) => (
                            <Popconfirm
                              title={`移除 GM「${a.name || '未命名'}」？`}
                              onConfirm={() => {
                                setAdmins((p) => p.filter((_, i) => i !== idx));
                                setDirty(true);
                              }}
                            >
                              <Button size="small" type="text" danger icon={<DeleteOutlined />} />
                            </Popconfirm>
                          ),
                        },
                      ]}
                    />
                  </Card>
                </Space>
              ),
            },
          ]}
        />
      </Card>
    </div>
  );
};
