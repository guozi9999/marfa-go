import React, { useEffect, useMemo, useState } from 'react';
import { Outlet, useLocation, useNavigate } from 'react-router-dom';
import { Avatar, Breadcrumb, Button, Dropdown, Layout, Menu, Space, Tooltip } from 'antd';
import type { MenuProps } from 'antd';
import {
  AimOutlined,
  BugOutlined,
  CodeOutlined,
  CompassOutlined,
  DashboardOutlined,
  DeploymentUnitOutlined,
  GiftOutlined,
  LogoutOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  ReloadOutlined,
  SettingOutlined,
  ShopOutlined,
  SkinOutlined,
  SlidersOutlined,
  ThunderboltOutlined,
  UserOutlined,
} from '@ant-design/icons';
import { gmApi } from '../api/gm';
import { useServerStatus } from '../contexts/ServerStatusContext';

const { Sider, Header, Content } = Layout;

interface RouteMeta {
  path: string;
  label: string;
  group: string;
}

const ROUTE_META: RouteMeta[] = [
  { path: '/', label: 'GM 运营', group: '运营控制' },
  { path: '/gameplay', label: '玩法倍率', group: '游戏数值' },
  { path: '/server', label: '核心参数', group: '游戏数值' },
  { path: '/spawns', label: '怪物刷新', group: '怪物与爆率' },
  { path: '/monsters', label: '怪物属性', group: '怪物与爆率' },
  { path: '/drops', label: '爆率 / 小极品', group: '怪物与爆率' },
  { path: '/items', label: '物品装备', group: '物品与技能' },
  { path: '/magics', label: '技能数值', group: '物品与技能' },
  { path: '/npcs', label: 'NPC / 商店', group: '世界与脚本' },
  { path: '/maps', label: '地图 / 传送门', group: '世界与脚本' },
  { path: '/teleports', label: '传送员', group: '世界与脚本' },
  { path: '/scripts', label: 'Lua 脚本', group: '世界与脚本' },
];

const NAV_ITEMS: MenuProps['items'] = [
  {
    type: 'group',
    label: '运营控制',
    children: [{ key: '/', icon: <DashboardOutlined />, label: 'GM 运营' }],
  },
  {
    type: 'group',
    label: '游戏数值',
    children: [
      { key: '/gameplay', icon: <SlidersOutlined />, label: '玩法倍率' },
      { key: '/server', icon: <SettingOutlined />, label: '核心参数' },
    ],
  },
  {
    type: 'group',
    label: '怪物与爆率',
    children: [
      { key: '/spawns', icon: <AimOutlined />, label: '怪物刷新' },
      { key: '/monsters', icon: <BugOutlined />, label: '怪物属性' },
      { key: '/drops', icon: <GiftOutlined />, label: '爆率 / 小极品' },
    ],
  },
  {
    type: 'group',
    label: '物品与技能',
    children: [
      { key: '/items', icon: <SkinOutlined />, label: '物品装备' },
      { key: '/magics', icon: <ThunderboltOutlined />, label: '技能数值' },
    ],
  },
  {
    type: 'group',
    label: '世界与脚本',
    children: [
      { key: '/npcs', icon: <ShopOutlined />, label: 'NPC / 商店' },
      { key: '/maps', icon: <DeploymentUnitOutlined />, label: '地图 / 传送门' },
      { key: '/teleports', icon: <CompassOutlined />, label: '传送员' },
      { key: '/scripts', icon: <CodeOutlined />, label: 'Lua 脚本' },
    ],
  },
];

export const AdminLayout: React.FC = () => {
  const location = useLocation();
  const navigate = useNavigate();
  const [collapsed, setCollapsed] = useState(false);
  const { account, connected, reloadingAll, reloadAll } = useServerStatus();

  const meta = useMemo(
    () => ROUTE_META.find((m) => m.path === location.pathname) ?? ROUTE_META[0],
    [location.pathname],
  );

  useEffect(() => {
    document.title = `${meta.label} · MarfaGo GM 管理后台`;
  }, [meta.label]);

  const handleLogout = async () => {
    try {
      await gmApi.logout();
    } finally {
      window.location.href = '/login';
    }
  };

  return (
    <Layout style={{ minHeight: '100vh' }}>
      <Sider
        className="admin-sider"
        theme="dark"
        width={224}
        collapsedWidth={64}
        collapsible
        collapsed={collapsed}
        onCollapse={setCollapsed}
        breakpoint="lg"
        trigger={null}
      >
        <div
          className="admin-sider-brand"
          style={{
            justifyContent: collapsed ? 'center' : 'flex-start',
            padding: collapsed ? 0 : '0 16px',
          }}
          onClick={() => navigate('/')}
          role="button"
          tabIndex={0}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') navigate('/');
          }}
        >
          <span className="logo-mark">M</span>
          {!collapsed && (
            <div style={{ minWidth: 0, lineHeight: 1.2 }}>
              <div style={{ fontSize: 14.5, fontWeight: 600 }}>MarfaGo GM</div>
              <span className="brand-sub">游戏服管理后台</span>
            </div>
          )}
        </div>
        <Menu
          theme="dark"
          mode="inline"
          selectedKeys={[location.pathname]}
          items={NAV_ITEMS}
          onClick={({ key }) => navigate(key)}
          style={{ borderRight: 0, paddingTop: 6, paddingBottom: 24 }}
        />
      </Sider>

      <Layout style={{ minWidth: 0 }}>
        <Header className="admin-header">
          <Space size={12} align="center">
            <Button
              type="text"
              icon={collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
              onClick={() => setCollapsed((c) => !c)}
              aria-label="切换菜单"
              style={{ width: 34, height: 34 }}
            />
            <Breadcrumb
              items={[
                { title: '管理后台' },
                { title: meta.group },
                { title: <span style={{ fontWeight: 500, color: '#0f172a' }}>{meta.label}</span> },
              ]}
            />
          </Space>

          <Space size={10} align="center">
            <Tooltip
              title={
                connected
                  ? '游戏服务端控制接口（127.0.0.1:7072）在线，保存配置后自动热重载'
                  : '未连接到游戏服务端（7072），保存配置仍会写入磁盘'
              }
            >
              <span
                className={`status-pill ${connected === null ? '' : connected ? 'online' : 'offline'}`}
              >
                <span className="status-dot" />
                {connected === null ? '检测连接中…' : connected ? '游戏服在线' : '游戏服离线'}
              </span>
            </Tooltip>

            <Tooltip title="立即热重载游戏服全部配置表与 Lua 脚本">
              <span>
                <Button
                  size="small"
                  icon={<ReloadOutlined />}
                  loading={reloadingAll}
                  disabled={!connected}
                  onClick={() => void reloadAll()}
                >
                  热重载全部
                </Button>
              </span>
            </Tooltip>

            <Dropdown
              placement="bottomRight"
              menu={{
                items: [
                  {
                    key: 'account-info',
                    disabled: true,
                    label: <span style={{ color: '#64748b', fontSize: 12 }}>当前账号：{account}</span>,
                  },
                  { type: 'divider' },
                  {
                    key: 'logout',
                    icon: <LogoutOutlined />,
                    danger: true,
                    label: '退出登录',
                    onClick: handleLogout,
                  },
                ],
              }}
            >
              <Button type="text" style={{ height: 36, paddingInline: 8, borderRadius: 8 }}>
                <Space size={8}>
                  <Avatar
                    size={26}
                    icon={<UserOutlined />}
                    style={{ backgroundColor: '#2563eb', fontSize: 13 }}
                  />
                  <span style={{ fontWeight: 500, color: '#0f172a' }}>{account}</span>
                </Space>
              </Button>
            </Dropdown>
          </Space>
        </Header>

        <Content className="admin-content">
          <div className="page-shell">
            <Outlet />
          </div>
        </Content>
      </Layout>
    </Layout>
  );
};
