import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Alert,
  App,
  AutoComplete,
  Button,
  Card,
  Col,
  Descriptions,
  Divider,
  Empty,
  Form,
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
import {
  CrownOutlined,
  FlagOutlined,
  HeartOutlined,
  LogoutOutlined,
  NotificationOutlined,
  ReloadOutlined,
  SendOutlined,
  StopOutlined,
  TeamOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { AdminPlayer, OpsResponse } from '../api/types';
import { KpiCard } from '../components/KpiCard';
import { PageHeader } from '../components/PageHeader';
import { useServerStatus } from '../contexts/ServerStatusContext';
import { filterAutoOption } from '../utils/saveFeedback';

const RELOAD_TARGETS = [
  { key: 'all', label: '重载全部', primary: true },
  { key: 'gameplay', label: '玩法倍率' },
  { key: 'drops', label: '爆率/小极品' },
  { key: 'items', label: '物品库' },
  { key: 'magics', label: '技能库' },
  { key: 'monsters', label: '怪物库' },
  { key: 'spawns', label: '地图刷怪' },
  { key: 'npcs', label: 'NPC/商店' },
  { key: 'maps', label: '地图/传送门' },
  { key: 'teleports', label: '传送员' },
  { key: 'server', label: '核心参数' },
  { key: 'scripts', label: 'Lua 脚本' },
];

type ActionType =
  | 'give-item'
  | 'add-gold'
  | 'move'
  | 'heal'
  | 'set-level'
  | 'set-exp'
  | 'set-skill'
  | 'kick';

export const DashboardPage: React.FC = () => {
  const { message } = App.useApp();
  const { setConnectedState } = useServerStatus();
  const [connected, setConnected] = useState(false);
  const [players, setPlayers] = useState<AdminPlayer[]>([]);
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [query, setQuery] = useState('');
  const [ops, setOps] = useState<OpsResponse>({ connected: false });
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [autoRefresh, setAutoRefresh] = useState(false);

  const [actionForm] = Form.useForm();
  const actionType = (Form.useWatch('action', actionForm) || 'give-item') as ActionType;
  const [broadcastMsg, setBroadcastMsg] = useState('');
  const [banType, setBanType] = useState<'ban-char' | 'ban-account' | 'ban-ip'>('ban-char');
  const [banTarget, setBanTarget] = useState('');
  const [banPermanent, setBanPermanent] = useState(true);
  const [castleOwner, setCastleOwner] = useState('');
  const [castleTax, setCastleTax] = useState<number | null>(null);

  const refresh = useCallback(
    async (silent = false) => {
      if (!silent) setLoading(true);
      try {
        const [pRes, oRes] = await Promise.all([
          gmApi.getPlayers(),
          gmApi.getOps().catch(() => ({ connected: false }) as OpsResponse),
        ]);
        const online = !!pRes.connected;
        setConnected(online);
        setConnectedState(online);
        const list = pRes.players || [];
        setPlayers(list);
        setSelectedId((prev) => (prev != null && list.some((p) => p.id === prev) ? prev : null));
        setOps(oRes);
        if (oRes.castle) {
          setCastleTax(oRes.castle.taxRate);
        }
      } catch (err) {
        if (!silent) message.error(`刷新失败：${(err as Error).message}`);
      } finally {
        if (!silent) setLoading(false);
      }
    },
    [message, setConnectedState],
  );

  useEffect(() => {
    void refresh();
  }, [refresh]);

  useEffect(() => {
    if (!autoRefresh) return;
    const timer = window.setInterval(() => {
      void refresh(true);
    }, 10000);
    return () => window.clearInterval(timer);
  }, [autoRefresh, refresh]);

  const selectedPlayer = useMemo(
    () => players.find((p) => p.id === selectedId) ?? null,
    [players, selectedId],
  );

  // 切换选中角色时同步更新等级与坐标预设值，减少重复填写。
  useEffect(() => {
    if (!selectedPlayer) return;
    actionForm.setFieldsValue({
      levelVal: selectedPlayer.level,
      map: selectedPlayer.map,
      x: selectedPlayer.x,
      y: selectedPlayer.y,
    });
  }, [selectedPlayer?.id]); // eslint-disable-line react-hooks/exhaustive-deps

  const runAction = async (body: Record<string, unknown>, okText: string): Promise<boolean> => {
    setBusy(true);
    try {
      const { data } = await gmApi.runAction(body);
      const online = !!data.connected;
      setConnected(online);
      setConnectedState(online);
      const list = data.players || [];
      setPlayers(list);
      setSelectedId((prev) => (prev != null && list.some((p) => p.id === prev) ? prev : null));
      const oRes = await gmApi.getOps().catch(() => ops);
      setOps(oRes);
      if (oRes.castle) {
        setCastleTax(oRes.castle.taxRate);
      }
      message.success(okText);
      return true;
    } catch (err) {
      message.error((err as Error).message);
      return false;
    } finally {
      setBusy(false);
    }
  };

  const handlePlayerAction = async () => {
    if (selectedId == null) return;
    const values = await actionForm.validateFields();
    const body: Record<string, unknown> = { action: values.action, player: selectedId };
    if (values.action === 'give-item') {
      body.item = String(values.item || '').trim();
      body.amount = values.count;
    } else if (values.action === 'add-gold') {
      body.amount = values.gold;
    } else if (values.action === 'move') {
      body.map = String(values.map || '').trim();
      body.x = values.x;
      body.y = values.y;
    } else if (values.action === 'set-level') {
      body.amount = values.levelVal;
    } else if (values.action === 'set-exp') {
      body.amount = values.expVal;
    } else if (values.action === 'set-skill') {
      body.item = String(values.skillName || '').trim();
      body.amount = values.skillLevel;
    }
    await runAction(body, '角色操作已执行');
  };

  const handleReload = async (target: string, label: string) => {
    setBusy(true);
    try {
      await gmApi.reload(target);
      message.success(`热重载 [${label}] 已生效`);
      setConnected(true);
      setConnectedState(true);
    } catch (err) {
      message.error(`热重载 [${label}] 失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  const mapTitleOf = useCallback(
    (mapId: string) => {
      const title = ops.mapNames?.[mapId.toLowerCase()];
      return title && title !== mapId ? `${title} (${mapId})` : mapId;
    },
    [ops.mapNames],
  );

  const filteredPlayers = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return players;
    return players.filter((p) => {
      const mapLabel = mapTitleOf(p.map).toLowerCase();
      return p.name.toLowerCase().includes(q) || mapLabel.includes(q);
    });
  }, [players, query, mapTitleOf]);

  const itemOptions = useMemo(() => (ops.items || []).map((v) => ({ value: v })), [ops.items]);
  const magicOptions = useMemo(() => (ops.magics || []).map((v) => ({ value: v })), [ops.magics]);
  const mapOptions = useMemo(
    () =>
      Object.entries(ops.mapNames || {}).map(([id, title]) => ({
        value: id,
        label: `${title} (${id})`,
      })),
    [ops.mapNames],
  );
  const guildOptions = useMemo(() => (ops.guilds || []).map((g) => ({ value: g.name })), [ops.guilds]);

  const denyEntries = useMemo(() => {
    const out: Array<{ label: string; unban: string; value: string; permanent: boolean }> = [];
    for (const d of ops.denyChar || []) out.push({ label: '角色', unban: 'unban-char', ...d });
    for (const d of ops.denyAccount || []) out.push({ label: '账号', unban: 'unban-account', ...d });
    for (const d of ops.denyIP || []) out.push({ label: 'IP', unban: 'unban-ip', ...d });
    return out;
  }, [ops.denyChar, ops.denyAccount, ops.denyIP]);

  const columns: ColumnsType<AdminPlayer> = [
    {
      title: '角色',
      dataIndex: 'name',
      width: 140,
      render: (v: string, r) => (
        <Space size={6}>
          <Typography.Text strong>{v}</Typography.Text>
          {r.id === selectedId && (
            <Tag color="blue" style={{ margin: 0, fontSize: 11, lineHeight: '16px' }}>
              当前
            </Tag>
          )}
        </Space>
      ),
    },
    {
      title: '等级',
      dataIndex: 'level',
      width: 72,
      className: 'tabular-nums',
      render: (lv: number) => `Lv.${lv}`,
    },
    {
      title: '位置（地图 · 坐标）',
      key: 'pos',
      render: (_, r) => (
        <span className="tabular-nums">
          <span>{mapTitleOf(r.map)}</span>
          <Typography.Text type="secondary" style={{ marginLeft: 6, fontSize: 12 }}>
            ({r.x}, {r.y})
          </Typography.Text>
        </span>
      ),
    },
    {
      title: '金币',
      dataIndex: 'gold',
      width: 120,
      align: 'right',
      render: (v: number) => <span className="tabular-nums">{v.toLocaleString('zh-CN')}</span>,
    },
    {
      title: '状态',
      dataIndex: 'dead',
      width: 76,
      align: 'center',
      render: (dead: boolean) => (
        <Tag color={dead ? 'error' : 'success'} style={{ margin: 0 }}>
          {dead ? '死亡' : '存活'}
        </Tag>
      ),
    },
    {
      title: '操作',
      key: 'select',
      width: 82,
      align: 'center',
      render: (_, r) => (
        <Button
          size="small"
          type={r.id === selectedId ? 'primary' : 'default'}
          onClick={(e) => {
            e.stopPropagation();
            setSelectedId(r.id);
          }}
        >
          {r.id === selectedId ? '已选' : '选择'}
        </Button>
      ),
    },
  ];

  const castle = ops.castle;

  return (
    <div>
      <PageHeader
        title="GM 运营控制台"
        description="在线角色管理、全服实时公告、沙巴克攻城战控制、封禁管理与配置热重载。"
        extra={
          <>
            <Space size={6} style={{ marginRight: 4 }}>
              <Switch size="small" checked={autoRefresh} onChange={setAutoRefresh} />
              <Typography.Text type="secondary" style={{ fontSize: 12.5 }}>
                10 秒自动刷新
              </Typography.Text>
            </Space>
            <Button icon={<ReloadOutlined />} loading={loading} onClick={() => void refresh()}>
              刷新状态
            </Button>
          </>
        }
      />

      {!connected && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16, borderRadius: 10 }}
          message="当前未连接到游戏服务端（127.0.0.1:7072）"
          description="启动游戏服务端后可执行在线角色操作、全服公告、沙巴克控制与配置热重载；各配置编辑页仍可正常读写磁盘文件。"
        />
      )}

      <Row gutter={[14, 14]} style={{ marginBottom: 16 }}>
        <Col xs={12} md={6}>
          <KpiCard
            title="在线角色"
            value={players.length}
            sub={players.filter((p) => p.dead).length > 0 ? `含 ${players.filter((p) => p.dead).length} 名阵亡` : '全员状态正常'}
            icon={<TeamOutlined />}
            tone="blue"
          />
        </Col>
        <Col xs={12} md={6}>
          <KpiCard
            title="活跃行会"
            value={ops.guilds?.length ?? 0}
            sub={castle?.ownerGuild ? `沙城主：${castle.ownerGuild}` : '暂无沙城归属'}
            icon={<FlagOutlined />}
            tone="emerald"
          />
        </Col>
        <Col xs={12} md={6}>
          <KpiCard
            title="当前封禁项"
            value={denyEntries.length}
            sub={`角色 ${ops.denyChar?.length ?? 0} · 账号 ${ops.denyAccount?.length ?? 0} · IP ${ops.denyIP?.length ?? 0}`}
            icon={<StopOutlined />}
            tone={denyEntries.length > 0 ? 'amber' : 'slate'}
          />
        </Col>
        <Col xs={12} md={6}>
          <KpiCard
            title="沙巴克状态"
            value={!connected ? '离线' : castle ? (castle.isAtWar ? '攻城中' : '休战') : '未初始化'}
            sub={castle ? `税率 ${castle.taxRate}% · 资金 ${castle.gold.toLocaleString('zh-CN')}` : '等待游戏服连接'}
            icon={<CrownOutlined />}
            tone={castle?.isAtWar ? 'rose' : 'slate'}
            valueColor={castle?.isAtWar ? '#dc2626' : undefined}
          />
        </Col>
      </Row>

      <Row gutter={[16, 16]} align="stretch">
        <Col xs={24} lg={15}>
          <Card
            size="small"
            className="gm-card gm-card-full"
            title={`在线角色 (${filteredPlayers.length})`}
            extra={
              <Input.Search
                allowClear
                size="small"
                placeholder="搜索角色名或地图"
                style={{ width: 210 }}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
            }
          >
            <Table<AdminPlayer>
              rowKey="id"
              size="small"
              className="compact-table"
              loading={loading}
              columns={columns}
              dataSource={filteredPlayers}
              pagination={{ pageSize: 10, hideOnSinglePage: true }}
              rowClassName={(r) =>
                r.id === selectedId ? 'spawn-row-selected clickable-row' : 'clickable-row'
              }
              onRow={(record) => ({
                onClick: () => setSelectedId(record.id),
              })}
            />
          </Card>
        </Col>

        <Col xs={24} lg={9}>
          <Card
            size="small"
            className="gm-card gm-card-full"
            title={
              selectedPlayer ? (
                <Space size={8}>
                  <span>角色操作</span>
                  <Tag color="blue" style={{ margin: 0 }}>
                    {selectedPlayer.name} · Lv.{selectedPlayer.level}
                  </Tag>
                </Space>
              ) : (
                '角色操作'
              )
            }
            extra={
              selectedPlayer && (
                <Space size={6}>
                  <Button
                    size="small"
                    icon={<HeartOutlined />}
                    disabled={!connected || busy}
                    onClick={() =>
                      void runAction(
                        { action: 'heal', player: selectedPlayer.id },
                        `已为 ${selectedPlayer.name} 恢复满血满蓝`,
                      )
                    }
                  >
                    {selectedPlayer.dead ? '复活' : '满血'}
                  </Button>
                  <Popconfirm
                    title={`确定强制将「${selectedPlayer.name}」踢下线吗？`}
                    onConfirm={() =>
                      runAction(
                        { action: 'kick', player: selectedPlayer.id },
                        `已踢出 ${selectedPlayer.name}`,
                      )
                    }
                  >
                    <Button size="small" danger icon={<LogoutOutlined />} disabled={!connected || busy}>
                      踢出
                    </Button>
                  </Popconfirm>
                </Space>
              )
            }
          >
            {!selectedPlayer ? (
              <div style={{ padding: '28px 0' }}>
                <Empty
                  image={Empty.PRESENTED_IMAGE_SIMPLE}
                  description="点击左侧任意在线角色即可执行发放、传送或调级操作"
                />
              </div>
            ) : (
              <Form
                form={actionForm}
                layout="vertical"
                size="middle"
                disabled={busy || !connected}
                initialValues={{ action: 'give-item', count: 1, levelVal: 35, expVal: 0, skillLevel: 3 }}
                onFinish={() => void handlePlayerAction()}
              >
                <Form.Item name="action" label="操作类型" style={{ marginBottom: 12 }}>
                  <Select
                    options={[
                      { value: 'give-item', label: '发放道具' },
                      { value: 'add-gold', label: '发放金币' },
                      { value: 'move', label: '传送到地图' },
                      { value: 'heal', label: '恢复生命与魔法 / 复活' },
                      { value: 'set-level', label: '调整角色等级' },
                      { value: 'set-exp', label: '设置当前经验' },
                      { value: 'set-skill', label: '学习 / 设置技能等级' },
                      { value: 'kick', label: '强制踢下线' },
                    ]}
                  />
                </Form.Item>

                {actionType === 'give-item' && (
                  <Row gutter={10}>
                    <Col span={16}>
                      <Form.Item
                        name="item"
                        label="道具全名"
                        rules={[{ required: true, message: '请输入道具名' }]}
                        style={{ marginBottom: 12 }}
                      >
                        <AutoComplete
                          options={itemOptions}
                          placeholder="输入或选择物品"
                          filterOption={filterAutoOption}
                        />
                      </Form.Item>
                    </Col>
                    <Col span={8}>
                      <Form.Item name="count" label="件数 (1-100)" rules={[{ required: true }]} style={{ marginBottom: 12 }}>
                        <InputNumber min={1} max={100} precision={0} style={{ width: '100%' }} />
                      </Form.Item>
                    </Col>
                  </Row>
                )}

                {actionType === 'add-gold' && (
                  <Form.Item
                    name="gold"
                    label="金币数量"
                    rules={[{ required: true, message: '请输入金币数量' }]}
                    style={{ marginBottom: 12 }}
                  >
                    <InputNumber min={1} precision={0} style={{ width: '100%' }} placeholder="例如 100000" />
                  </Form.Item>
                )}

                {actionType === 'move' && (
                  <>
                    <Form.Item
                      name="map"
                      label="目标地图"
                      rules={[{ required: true, message: '请输入地图编号' }]}
                      style={{ marginBottom: 12 }}
                    >
                      <AutoComplete
                        options={mapOptions}
                        placeholder="如 3 或 盟重省"
                        filterOption={filterAutoOption}
                      />
                    </Form.Item>
                    <Row gutter={10}>
                      <Col span={12}>
                        <Form.Item name="x" label="坐标 X" rules={[{ required: true }]} style={{ marginBottom: 12 }}>
                          <InputNumber min={0} precision={0} style={{ width: '100%' }} />
                        </Form.Item>
                      </Col>
                      <Col span={12}>
                        <Form.Item name="y" label="坐标 Y" rules={[{ required: true }]} style={{ marginBottom: 12 }}>
                          <InputNumber min={0} precision={0} style={{ width: '100%' }} />
                        </Form.Item>
                      </Col>
                    </Row>
                  </>
                )}

                {actionType === 'set-level' && (
                  <Form.Item name="levelVal" label="目标等级（1–65535）" rules={[{ required: true }]} style={{ marginBottom: 12 }}>
                    <InputNumber min={1} max={65535} precision={0} style={{ width: '100%' }} />
                  </Form.Item>
                )}

                {actionType === 'set-exp' && (
                  <Form.Item name="expVal" label="经验数值" rules={[{ required: true }]} style={{ marginBottom: 12 }}>
                    <InputNumber min={0} precision={0} style={{ width: '100%' }} />
                  </Form.Item>
                )}

                {actionType === 'set-skill' && (
                  <Row gutter={10}>
                    <Col span={16}>
                      <Form.Item name="skillName" label="技能名称或编号" rules={[{ required: true }]} style={{ marginBottom: 12 }}>
                        <AutoComplete
                          options={magicOptions}
                          placeholder="例如 烈火剑法"
                          filterOption={filterAutoOption}
                        />
                      </Form.Item>
                    </Col>
                    <Col span={8}>
                      <Form.Item name="skillLevel" label="等级 (0-3)" rules={[{ required: true }]} style={{ marginBottom: 12 }}>
                        <InputNumber min={0} max={3} precision={0} style={{ width: '100%' }} />
                      </Form.Item>
                    </Col>
                  </Row>
                )}

                <Button
                  type="primary"
                  htmlType="submit"
                  block
                  loading={busy}
                  danger={actionType === 'kick'}
                  style={{ marginTop: 4 }}
                >
                  执行操作
                </Button>
              </Form>
            )}
          </Card>
        </Col>
      </Row>

      <Row gutter={[16, 16]} align="stretch" style={{ marginTop: 16 }}>
        <Col xs={24} lg={12}>
          <Card size="small" className="gm-card gm-card-full" title="全服公告与沙巴克攻城战">
            <Space direction="vertical" size={14} style={{ width: '100%' }}>
              <Space.Compact style={{ width: '100%' }}>
                <Input
                  prefix={<NotificationOutlined style={{ color: '#64748b' }} />}
                  placeholder="输入全服实时公告内容，回车直接发送…"
                  value={broadcastMsg}
                  disabled={!connected || busy}
                  onChange={(e) => setBroadcastMsg(e.target.value)}
                  onPressEnter={async () => {
                    if (!broadcastMsg.trim()) return;
                    const ok = await runAction({ action: 'broadcast', message: broadcastMsg.trim() }, '全服公告已发送');
                    if (ok) setBroadcastMsg('');
                  }}
                />
                <Button
                  type="primary"
                  icon={<SendOutlined />}
                  disabled={!connected || busy || !broadcastMsg.trim()}
                  onClick={async () => {
                    const ok = await runAction({ action: 'broadcast', message: broadcastMsg.trim() }, '全服公告已发送');
                    if (ok) setBroadcastMsg('');
                  }}
                >
                  发送
                </Button>
              </Space.Compact>

              {castle && (
                <Descriptions size="small" column={2} bordered>
                  <Descriptions.Item label="城堡">{castle.name || '沙巴克'}</Descriptions.Item>
                  <Descriptions.Item label="城主行会">{castle.ownerGuild || '无'}</Descriptions.Item>
                  <Descriptions.Item label="攻城状态">
                    <Tag color={castle.isAtWar ? 'error' : 'default'} style={{ margin: 0 }}>
                      {castle.isAtWar ? '进行中' : '休战'}
                    </Tag>
                  </Descriptions.Item>
                  <Descriptions.Item label="税率 / 资金">
                    <span className="tabular-nums">
                      {castle.taxRate}% / {castle.gold.toLocaleString('zh-CN')}
                    </span>
                  </Descriptions.Item>
                  <Descriptions.Item label="城门生命" span={2}>
                    <span className="tabular-nums">
                      {castle.doorHP} / {castle.maxDoorHP}
                    </span>{' '}
                    <Tag color={castle.doorOpen ? 'green' : 'orange'} style={{ marginLeft: 4 }}>
                      {castle.doorOpen ? '开启' : '关闭'}
                    </Tag>
                  </Descriptions.Item>
                </Descriptions>
              )}

              <Space wrap style={{ width: '100%', justifyContent: 'space-between' }}>
                <Space>
                  <Button
                    type="primary"
                    disabled={!connected || busy}
                    onClick={() => void runAction({ action: 'castle-start-war' }, '已开启沙巴克攻城战')}
                  >
                    开启攻城战
                  </Button>
                  <Popconfirm
                    title="确定结束当前攻城战吗？"
                    onConfirm={() => runAction({ action: 'castle-end-war' }, '已结束沙巴克攻城战')}
                  >
                    <Button danger disabled={!connected || busy}>
                      结束攻城战
                    </Button>
                  </Popconfirm>
                </Space>
                <Space size={6}>
                  <Switch
                    checked={!!ops.wordFilterEnabled}
                    disabled={!connected || busy}
                    onChange={(checked) =>
                      void runAction({ action: 'toggle-wordfilter', amount: checked ? 1 : 0 }, '已切换敏感词过滤')
                    }
                  />
                  <Typography.Text style={{ fontSize: 13 }}>聊天敏感词过滤</Typography.Text>
                </Space>
              </Space>

              <Divider style={{ margin: '2px 0' }} />

              <Space wrap size={8} style={{ width: '100%' }}>
                <Space.Compact>
                  <AutoComplete
                    style={{ width: 185 }}
                    options={guildOptions}
                    placeholder="城主行会（留空清空）"
                    value={castleOwner}
                    disabled={!connected || busy}
                    onChange={setCastleOwner}
                  />
                  <Button
                    disabled={!connected || busy}
                    onClick={() =>
                      void runAction({ action: 'castle-set-owner', target: castleOwner.trim() }, '已更新城主行会')
                    }
                  >
                    设为城主
                  </Button>
                </Space.Compact>

                <Space.Compact>
                  <InputNumber
                    min={0}
                    max={100}
                    suffix="%"
                    style={{ width: 92 }}
                    value={castleTax}
                    disabled={!connected || busy}
                    onChange={setCastleTax}
                  />
                  <Button
                    disabled={!connected || busy || castleTax == null}
                    onClick={() =>
                      void runAction({ action: 'castle-set-tax', amount: castleTax ?? 0 }, '已更新沙巴克税率')
                    }
                  >
                    改税率
                  </Button>
                </Space.Compact>
              </Space>
            </Space>
          </Card>
        </Col>

        <Col xs={24} lg={12}>
          <Card size="small" className="gm-card gm-card-full" title="封号 / 封角色 / 封 IP 管理">
            <Space direction="vertical" size={14} style={{ width: '100%' }}>
              <Space wrap size={8} style={{ width: '100%' }}>
                <Space.Compact style={{ flex: '1 1 260px' }}>
                  <Select
                    style={{ width: 112 }}
                    value={banType}
                    onChange={setBanType}
                    options={[
                      { value: 'ban-char', label: '封禁角色' },
                      { value: 'ban-account', label: '封禁账号' },
                      { value: 'ban-ip', label: '封禁 IP' },
                    ]}
                  />
                  <Input
                    style={{ flex: 1, minWidth: 150 }}
                    placeholder="输入目标角色 / 账号 / IP"
                    value={banTarget}
                    disabled={!connected || busy}
                    onChange={(e) => setBanTarget(e.target.value)}
                  />
                </Space.Compact>
                <Space size={6}>
                  <Switch size="small" checked={banPermanent} onChange={setBanPermanent} />
                  <Typography.Text style={{ fontSize: 12.5 }}>永久落盘</Typography.Text>
                </Space>
                <Button
                  danger
                  type="primary"
                  disabled={!connected || busy || !banTarget.trim()}
                  onClick={async () => {
                    const ok = await runAction(
                      { action: banType, target: banTarget.trim(), permanent: banPermanent },
                      `已封禁 ${banTarget.trim()}`,
                    );
                    if (ok) setBanTarget('');
                  }}
                >
                  执行封禁
                </Button>
              </Space>

              <div className="subtle-panel" style={{ minHeight: 112 }}>
                <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 8 }}>
                  当前封禁列表（点击标签右侧 × 立即解封）：
                </Typography.Text>
                {denyEntries.length === 0 ? (
                  <Typography.Text type="secondary" style={{ fontSize: 13 }}>
                    暂无封禁记录
                  </Typography.Text>
                ) : (
                  <Space wrap size={[6, 8]}>
                    {denyEntries.map((entry) => (
                      <Tag
                        key={`${entry.unban}-${entry.value}`}
                        color={entry.permanent ? 'red' : 'orange'}
                        closable={connected && !busy}
                        onClose={(e) => {
                          e.preventDefault();
                          void runAction(
                            { action: entry.unban, target: entry.value },
                            `已解封 ${entry.value}`,
                          );
                        }}
                      >
                        [{entry.label}] {entry.value} {entry.permanent ? '· 永久' : '· 临时'}
                      </Tag>
                    ))}
                  </Space>
                )}
              </div>

              {(ops.guilds?.length ?? 0) > 0 && (
                <div>
                  <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 6 }}>
                    当前活跃行会（点击可填入城主行会）：
                  </Typography.Text>
                  <Space wrap size={[6, 6]}>
                    {(ops.guilds || []).map((g) => (
                      <Tag
                        key={g.name}
                        style={{ cursor: 'pointer', margin: 0 }}
                        color={castle?.ownerGuild === g.name ? 'gold' : 'default'}
                        onClick={() => setCastleOwner(g.name)}
                      >
                        {g.name} ({g.memberCount}人)
                      </Tag>
                    ))}
                  </Space>
                </div>
              )}
            </Space>
          </Card>
        </Col>
      </Row>

      <Card
        size="small"
        className="gm-card"
        title={
          <Space size={6}>
            <ThunderboltOutlined style={{ color: '#2563eb' }} />
            <span>配置与 Lua 脚本一键热重载</span>
          </Space>
        }
        style={{ marginTop: 16 }}
      >
        <Space wrap size={[8, 8]}>
          {RELOAD_TARGETS.map((item) => (
            <Button
              key={item.key}
              type={item.primary ? 'primary' : 'default'}
              disabled={!connected || busy}
              onClick={() => void handleReload(item.key, item.label)}
            >
              {item.label}
            </Button>
          ))}
        </Space>
      </Card>
    </div>
  );
};
