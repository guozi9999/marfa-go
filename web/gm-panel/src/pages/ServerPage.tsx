import React, { useCallback, useEffect, useState } from 'react';
import { App, Button, Card, Col, Input, InputNumber, Row, Space, Table, Tabs, Typography } from 'antd';
import { DeleteOutlined, PlusOutlined, ReloadOutlined, SaveOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { AdminEntry } from '../api/types';

type FieldSpec = [string, string, string, 'text' | 'number'];

const BIRTH_SPEC: FieldSpec[] = [
  ['game', 'homeMap', '默认出生/回城地图', 'text'],
  ['game', 'homeX', '默认出生 X', 'number'],
  ['game', 'homeY', '默认出生 Y', 'number'],
  ['game', 'redHomeMap', '红名回城地图', 'text'],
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
  ['economy', 'upgradeMaterial', '武器升级所需矿石', 'text'],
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
  level: number;
  exp: number;
}

export const ServerPage: React.FC = () => {
  const { message } = App.useApp();
  const [serverData, setServerData] = useState<Record<string, Record<string, unknown>>>({});
  const [startingItems, setStartingItems] = useState('');
  const [expRows, setExpRows] = useState<ExpRow[]>([]);
  const [curveScale, setCurveScale] = useState(100);
  const [curveMaxLv, setCurveMaxLv] = useState(60);
  const [notice, setNotice] = useState('');
  const [wordFilter, setWordFilter] = useState('');
  const [admins, setAdmins] = useState<AdminEntry[]>([]);
  const [busy, setBusy] = useState(false);

  const loadAll = useCallback(async () => {
    setBusy(true);
    try {
      const data = await gmApi.getServerConfig();
      const srv = data.server || {};
      setServerData(srv);
      const startArr = srv.player?.startingItems;
      setStartingItems(Array.isArray(startArr) ? startArr.join(',') : '');

      const rows: ExpRow[] = [];
      for (const [k, v] of Object.entries(data.expTable?.levels || {})) {
        const lv = Number(k.replace(/^level/i, ''));
        if (lv > 0 && v > 0) rows.push({ level: lv, exp: Number(v) });
      }
      rows.sort((a, b) => a.level - b.level);
      setExpRows(rows);
      setNotice(data.notice || '');
      setWordFilter(data.wordFilter || '');
      setAdmins(data.admins || []);
    } catch (err) {
      message.error(`加载配置失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  }, [message]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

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
  };

  const renderSpecGrid = (spec: FieldSpec[]) => (
    <Row gutter={[14, 14]}>
      {spec.map(([sec, key, label, type]) => {
        const val = serverData[sec]?.[key];
        return (
          <Col xs={24} sm={12} md={8} lg={6} key={`${sec}.${key}`}>
            <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 4 }}>
              {label}
            </Typography.Text>
            {type === 'text' ? (
              <Input
                placeholder="默认"
                value={val == null ? '' : String(val)}
                onChange={(e) => setField(sec, key, e.target.value.trim() || undefined)}
              />
            ) : (
              <InputNumber
                placeholder="默认"
                style={{ width: '100%' }}
                value={val == null ? null : Number(val)}
                onChange={(v) => setField(sec, key, v)}
              />
            )}
          </Col>
        );
      })}
    </Row>
  );

  const handleSave = async () => {
    setBusy(true);
    try {
      const nextServer = {
        ...serverData,
        player: {
          ...(serverData.player || {}),
          startingItems: startingItems.trim()
            ? startingItems.split(/[,，]/).map((s) => s.trim()).filter(Boolean)
            : [],
        },
      };
      const levels: Record<string, number> = {};
      for (const r of expRows) {
        if (r.level > 0 && r.exp > 0) levels[`Level${r.level}`] = r.exp;
      }
      const res = await gmApi.saveServerConfig({
        server: nextServer,
        expTable: { highLevel: 1000, killMonExpMultiple: 1, baseExp: 100, levels },
        notice,
        wordFilter,
        admins,
      });
      message.success(res.data.applied ? '全部核心参数、经验表与公告已热重载生效！' : '已保存到磁盘（待开服读取）。');
    } catch (err) {
      message.error(`保存失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <div className="page-header-row">
        <div>
          <Typography.Title level={3} className="page-title">
            核心参数、经验表与公告
          </Typography.Title>
          <Typography.Paragraph className="page-desc">
            管理 server.jsonc 运行参数、exp_table.jsonc 升级经验曲线、登录公告、屏蔽词表与游戏内 GM 权限表。
          </Typography.Paragraph>
        </div>
        <Space>
          <Button icon={<ReloadOutlined />} disabled={busy} onClick={() => void loadAll()}>
            重新加载
          </Button>
          <Button type="primary" icon={<SaveOutlined />} loading={busy} onClick={() => void handleSave()}>
            保存全部配置并热重载
          </Button>
        </Space>
      </div>

      <Card size="small">
        <Tabs
          items={[
            {
              key: 'birth',
              label: '新手出生与角色上限',
              children: (
                <Space direction="vertical" size={16} style={{ width: '100%' }}>
                  {renderSpecGrid(BIRTH_SPEC)}
                  <div>
                    <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 4 }}>
                      新手建号赠送物品（逗号分隔，如：乌木剑,布衣(男),金创药(小量)）
                    </Typography.Text>
                    <Input
                      placeholder="留空使用默认新手装"
                      value={startingItems}
                      onChange={(e) => setStartingItems(e.target.value)}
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
                <>
                  <Space wrap style={{ marginBottom: 12 }}>
                    <InputNumber addonBefore="系数" min={1} style={{ width: 140 }} value={curveScale} onChange={(v) => setCurveScale(v ?? 100)} />
                    <InputNumber addonBefore="最大级数" min={1} max={200} style={{ width: 140 }} value={curveMaxLv} onChange={(v) => setCurveMaxLv(v ?? 60)} />
                    <Button onClick={() => {
                      const next: ExpRow[] = [];
                      for (let lv = 1; lv <= curveMaxLv; lv++) next.push({ level: lv, exp: lv * lv * curveScale });
                      setExpRows(next);
                      message.info(`已生成 1–${curveMaxLv} 级经验曲线，请点击顶部保存按钮生效。`);
                    }}>
                      按 Lv²×系数 生成曲线
                    </Button>
                    <Button type="primary" icon={<PlusOutlined />} onClick={() => {
                      const nextLv = expRows.reduce((m, r) => Math.max(m, r.level), 0) + 1;
                      setExpRows((p) => [...p, { level: nextLv, exp: nextLv * nextLv * 100 }]);
                    }}>
                      新增等级行
                    </Button>
                  </Space>
                  <Table<ExpRow>
                    rowKey={(_, i) => String(i)}
                    size="small"
                    className="compact-table"
                    dataSource={expRows}
                    pagination={{ pageSize: 25, showSizeChanger: true }}
                    columns={[
                      {
                        title: '等级 (LevelN)',
                        width: 160,
                        render: (_, r, idx) => (
                          <InputNumber size="small" min={1} value={r.level} onChange={(v) => setExpRows((p) => { const n = [...p]; n[idx] = { ...n[idx], level: v ?? 1 }; return n; })} />
                        ),
                      },
                      {
                        title: '升级所需经验',
                        render: (_, r, idx) => (
                          <InputNumber size="small" min={1} style={{ width: 220 }} value={r.exp} onChange={(v) => setExpRows((p) => { const n = [...p]; n[idx] = { ...n[idx], exp: v ?? 1 }; return n; })} />
                        ),
                      },
                      {
                        title: '',
                        width: 60,
                        render: (_, __, idx) => (
                          <Button size="small" type="text" danger icon={<DeleteOutlined />} onClick={() => setExpRows((p) => p.filter((_, i) => i !== idx))} />
                        ),
                      },
                    ]}
                  />
                </>
              ),
            },
            {
              key: 'ops',
              label: '登录公告、屏蔽词与 GM 权限',
              children: (
                <Space direction="vertical" size={16} style={{ width: '100%' }}>
                  <Row gutter={[16, 16]}>
                    <Col xs={24} md={12}>
                      <Typography.Text strong style={{ display: 'block', marginBottom: 6 }}>
                        玩家登录公告（notice/notice.jsonc）
                      </Typography.Text>
                      <Input.TextArea
                        rows={8}
                        placeholder="欢迎来到 MarfaGo！"
                        value={notice}
                        onChange={(e) => setNotice(e.target.value)}
                      />
                    </Col>
                    <Col xs={24} md={12}>
                      <Typography.Text strong style={{ display: 'block', marginBottom: 6 }}>
                        敏感词表（WordFilter.txt，每行一个）
                      </Typography.Text>
                      <Input.TextArea
                        rows={8}
                        placeholder="每行输入一个敏感词"
                        value={wordFilter}
                        onChange={(e) => setWordFilter(e.target.value)}
                      />
                    </Col>
                  </Row>

                  <Card
                    size="small"
                    type="inner"
                    title="游戏内 GM 权限表（guards/admin_list.jsonc）"
                    extra={
                      <Button size="small" icon={<PlusOutlined />} onClick={() => setAdmins((p) => [...p, { name: '', level: 10, ip: '*' }])}>
                        添加 GM 角色
                      </Button>
                    }
                  >
                    <Table<AdminEntry>
                      rowKey={(_, i) => String(i)}
                      size="small"
                      pagination={false}
                      dataSource={admins}
                      columns={[
                        {
                          title: '角色名称',
                          render: (_, a, idx) => (
                            <Input size="small" value={a.name} onChange={(e) => setAdmins((p) => { const n = [...p]; n[idx] = { ...n[idx], name: e.target.value }; return n; })} />
                          ),
                        },
                        {
                          title: '权限等级 (1–10)',
                          width: 140,
                          render: (_, a, idx) => (
                            <InputNumber size="small" min={1} max={10} value={a.level} onChange={(v) => setAdmins((p) => { const n = [...p]; n[idx] = { ...n[idx], level: v ?? 10 }; return n; })} />
                          ),
                        },
                        {
                          title: '允许 IP（* 不限）',
                          width: 180,
                          render: (_, a, idx) => (
                            <Input size="small" value={a.ip} onChange={(e) => setAdmins((p) => { const n = [...p]; n[idx] = { ...n[idx], ip: e.target.value }; return n; })} />
                          ),
                        },
                        {
                          title: '',
                          width: 50,
                          render: (_, __, idx) => (
                            <Button size="small" type="text" danger icon={<DeleteOutlined />} onClick={() => setAdmins((p) => p.filter((_, i) => i !== idx))} />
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
